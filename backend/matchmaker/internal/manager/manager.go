package manager

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"matchmaker/internal/consts"
	"matchmaker/internal/queue"
	"net/http"

	kivik "github.com/go-kivik/kivik/v4"
	"github.com/gorilla/websocket"
)

var websocketUpgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

func NewManager(users *kivik.DB) *Manager {
	return &Manager{
		clients: make(map[*Client]bool),
		session: make(map[string]*Session),
		waiting: make(map[string]*Client),
		Users:   users,
		httpClient: &http.Client{
			Timeout: consts.GameServerTimeout,
		},
	}
}

func newID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		log.Println("Failed to generate ID:", err)
		return ""
	}
	return hex.EncodeToString(b)
}

func (m *Manager) ServeWS(
	w http.ResponseWriter,
	r *http.Request,
	game string,
	queueHandler *queue.Handler,
) {
	log.Println("New WebSocket connection attempt")

	playerID := r.URL.Query().Get("player_id")
	if playerID == "" {
		http.Error(w, "player_id is required", http.StatusBadRequest)
		return
	}

	conn, err := websocketUpgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println("WebSocket upgrade failed:", err)
		return
	}

	client := NewClient(conn, m)
	client.playerID = playerID

	m.addClient(client)

	log.Printf(
		"WebSocket connected for player %s (game: %s)",
		playerID,
		game,
	)

	if err := queueHandler.JoinQueuePlayer(r.Context(), playerID, game); err != nil {
		log.Printf("Failed to add player %s to queue: %v", playerID, err)
		_ = conn.WriteMessage(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(
				websocket.ClosePolicyViolation,
				"Failed to join matchmaking queue",
			),
		)
		_ = conn.Close()
		m.removeClient(client)
		return
	}

	log.Printf("Player %s successfully joined the queue", playerID)

	go client.writeMessages()
	go client.readMessages()
}

func (m *Manager) addClient(c *Client) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.clients[c] = true
}

func (m *Manager) removeClient(c *Client) {
	m.mu.Lock()

	if !m.clients[c] {
		m.mu.Unlock()
		return
	}

	log.Println("Removing client:", c.id)
	delete(m.clients, c)

	m.mu.Unlock()

	// Remove the player from the matchmaking queue without holding m.mu.
	if queue.RemovePlayerFromQueue(c.playerID) {
		log.Printf(
			"Player %q removed from matchmaking queue after disconnect",
			c.playerID,
		)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	for game, waitingClient := range m.waiting {
		if waitingClient == c {
			delete(m.waiting, game)
		}
	}

	session := c.session
	c.session = nil

	if session != nil {
		opponentIndex := 1 - c.playerIndex
		opponent := session.Players[opponentIndex]

		delete(m.session, session.ID)

		if opponent != nil && m.clients[opponent] {
			opponent.session = nil

			m.send(opponent, Message{
				Type:      "session.opponent_disconnected",
				SessionID: session.ID,
			})
		}
	}
}

func (m *Manager) send(c *Client, msg Message) {
	data, err := json.Marshal(msg)
	if err != nil {
		log.Println("Failed to encode message:", err)
		return
	}

	select {
	case c.egress <- data:
	default:
		log.Println("Client outgoing queue is full:", c.id)
	}
}

func (m *Manager) CreateMatchedSession(
	playerAID string,
	playerBID string,
	game string,
) bool {
	log.Printf(
		"CreateMatchedSession called: A=%q, B=%q, game=%q",
		playerAID,
		playerBID,
		game,
	)

	m.mu.Lock()

	var playerA, playerB *Client

	for c := range m.clients {
		if c.playerID == playerAID {
			playerA = c
		}
		if c.playerID == playerBID {
			playerB = c
		}
	}

	if playerA == nil || playerB == nil {
		m.mu.Unlock()
		log.Printf("Cannot create session: player not connected")
		return false
	}

	if playerA == playerB {
		m.mu.Unlock()
		log.Printf("Cannot create session: both IDs resolve to the same client")
		return false
	}

	if playerA.session != nil || playerB.session != nil {
		m.mu.Unlock()
		log.Printf("Cannot create session: a player already has a session")
		return false
	}

	sessionID := newID()
	if sessionID == "" {
		m.mu.Unlock()
		log.Println("Cannot create session: failed to generate session ID")
		return false
	}

	session := &Session{
		ID:      sessionID,
		Game:    game,
		Players: [2]*Client{playerA, playerB},
	}

	m.session[session.ID] = session

	playerA.session = session
	playerA.playerIndex = 0

	playerB.session = session
	playerB.playerIndex = 1

	m.mu.Unlock()

	created := m.createOnGameServer(CreateMatchRequest{
		ID:   sessionID,
		Game: game,
		Players: []string{
			playerAID,
			playerBID,
		},
	})
	if !created {
		m.undoSession(session)
		return false
	}

	// Spillserver confirmed. Now finalize the match.
	m.mu.Lock()
	defer m.mu.Unlock()

	// Ensure these clients still belong to this session.
	if m.session[sessionID] != session ||
		playerA.session != session ||
		playerB.session != session {
		log.Printf(
			"Session %s changed before confirmation could be applied",
			sessionID,
		)
		delete(m.session, session.ID)
		for _, p := range session.Players {
			if p != nil && p.session == session {
				p.session = nil
			}
		}
		return false
	}

	removedA := queue.RemovePlayerFromQueue(playerAID)
	removedB := queue.RemovePlayerFromQueue(playerBID)

	log.Printf(
		"Queue removal after Spillserver confirmation: %s=%t, %s=%t",
		playerAID, removedA,
		playerBID, removedB,
	)

	playerA.closeAfterSend = true
	playerB.closeAfterSend = true

	m.send(playerA, Message{
		Type:        "session.ready",
		SessionID:   session.ID,
		PlayerID:    playerA.playerID,
		PlayerIndex: 0,
		Game:        game,
	})

	m.send(playerB, Message{
		Type:        "session.ready",
		SessionID:   session.ID,
		PlayerID:    playerB.playerID,
		PlayerIndex: 1,
		Game:        game,
	})

	log.Printf(
		"Session %s confirmed; clients marked for closure",
		sessionID,
	)

	return true
}

type matchOutcome int

const (
	matchCreated      matchOutcome = iota
	matchRejected                  // the game server answered no (4xx)
	serverUnreachable              // no answer, or a 5xx
)

// createOnGameServer tries the game servers for the game in turn until one
// creates the match.
func (m *Manager) createOnGameServer(match CreateMatchRequest) bool {
	if m.Servers == nil {
		log.Println("Cannot create match: the list of game servers is not set up")
		return false
	}

	ctx, cancel := context.WithTimeout(context.Background(), consts.ServerListTimeout)
	addrs, err := m.Servers.Candidates(ctx, match.Game)
	cancel()
	if err != nil {
		log.Printf("Cannot create match: %v", err)
		return false
	}
	if len(addrs) == 0 {
		log.Printf(
			"Cannot create match: %s/%s has no game server for %q",
			consts.ConfigDB, consts.ServersDoc, match.Game,
		)
		return false
	}

	for _, addr := range addrs {
		match.Server = addr

		switch m.postMatch(addr, match) {
		case matchCreated:
			m.Servers.MarkOK(addr)
			return true

		case matchRejected:
			// Not offered to the next server
			return false

		case serverUnreachable:
			m.Servers.MarkFailed(addr)
		}
	}

	log.Printf(
		"No game server could create session %s (%s), tried %d",
		match.ID, match.Game, len(addrs),
	)
	return false
}

func (m *Manager) postMatch(addr string, match CreateMatchRequest) matchOutcome {
	body, err := json.Marshal(match)
	if err != nil {
		log.Printf("Failed to encode match request: %v", err)
		return matchRejected
	}

	req, err := http.NewRequest(
		http.MethodPost,
		"http://"+addr+consts.MATCH_PATH,
		bytes.NewReader(body),
	)
	if err != nil {
		log.Printf("Failed to create match request for game server %s: %v", addr, err)
		return serverUnreachable
	}

	req.Header.Set("Content-Type", "application/json")

	client := m.httpClient
	if client == nil {
		client = &http.Client{Timeout: consts.GameServerTimeout}
	}

	resp, err := client.Do(req)
	if err != nil {
		log.Printf("Game server %s did not answer: %v", addr, err)
		return serverUnreachable
	}
	defer resp.Body.Close()

	if resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices {
		log.Printf(
			"Spillserver %s confirmed session %s (status=%s)",
			addr,
			match.ID,
			resp.Status,
		)
		return matchCreated
	}

	responseBody, _ := io.ReadAll(resp.Body)
	log.Printf(
		"Game server %s rejected session %s: status=%s body=%s",
		addr,
		match.ID,
		resp.Status,
		string(responseBody),
	)

	if resp.StatusCode >= 500 {
		return serverUnreachable
	}
	return matchRejected
}

func (m *Manager) undoSession(session *Session) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.session, session.ID)
	for _, p := range session.Players {
		if p != nil && p.session == session {
			p.session = nil
		}
	}
}

func (m *Manager) handleMessage(c *Client, data []byte) {
	var msg Message

	if err := json.Unmarshal(data, &msg); err != nil {
		log.Println("Invalid client message:", err)
		return
	}

	switch msg.Type {
	case "session.join":
		if msg.Game == "" {
			return
		}
		m.joinSession(c, msg.Game)

	case "game.message", "chat.message":
		m.relay(c, msg)

	default:
		log.Println("Unknown message type:", msg.Type)
	}
}

func (m *Manager) joinSession(c *Client, game string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.clients[c] || c.session != nil {
		return
	}

	opponent := m.waiting[game]

	if opponent == nil || opponent == c || !m.clients[opponent] {
		m.waiting[game] = c
		m.send(c, Message{Type: "session.waiting"})
		return
	}

	delete(m.waiting, game)

	sessionID := newID()
	if sessionID == "" {
		return
	}

	session := &Session{
		ID:      sessionID,
		Game:    game,
		Players: [2]*Client{opponent, c},
	}

	m.session[session.ID] = session

	opponent.session = session
	opponent.playerIndex = 0

	c.session = session
	c.playerIndex = 1

	for index, player := range session.Players {
		m.send(player, Message{
			Type:        "session.ready",
			SessionID:   session.ID,
			PlayerID:    player.playerID,
			PlayerIndex: index,
			Game:        game,
		})
	}
}

func (m *Manager) relay(c *Client, msg Message) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if !m.clients[c] || c.session == nil {
		return
	}

	session := c.session
	opponentIndex := 1 - c.playerIndex
	opponent := session.Players[opponentIndex]

	if opponent == nil || !m.clients[opponent] {
		log.Println("Missing client or opponent")
		return
	}

	m.send(opponent, Message{
		Type:        msg.Type,
		SessionID:   session.ID,
		PlayerID:    c.playerID,
		PlayerIndex: c.playerIndex,
		Payload:     msg.Payload,
	})
}

var _ interface {
	CreateMatchedSession(string, string, string) bool
} = (*Manager)(nil)
