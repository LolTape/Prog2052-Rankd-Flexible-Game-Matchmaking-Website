package manager

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"main/matchmaker/internal/consts"
	"main/matchmaker/internal/queue"
	"net/http"
	"os"
	"time"

	kivik "github.com/go-kivik/kivik/v4"
	"github.com/gorilla/websocket"
)

var websocketUpgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	// Configure CheckOrigin appropriately for your frontend.
	// Do not leave unrestricted origins in production.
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

// ServeWS upgrades an HTTP connection and registers the client.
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

	// Immediately join the matchmaking queue.
	if err := queueHandler.JoinQueuePlayer(r.Context(), playerID); err != nil {
		log.Printf("Failed to add player %s to queue: %v", playerID, err)
		conn.WriteMessage(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(
				websocket.ClosePolicyViolation,
				"Failed to join matchmaking queue",
			),
		)
		conn.Close()
		m.removeClient(client)
		return
	}

	log.Printf("Player %s successfully joined the queue", playerID)

	// Start WebSocket read/write loops.
	go client.writeMessages()
	go client.readMessages()
}

func (m *Manager) addClient(c *Client) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.clients[c] = true
}

func (m *Manager) removeClient(c *Client) {
	// Remove the player from the matchmaking queue first.
	if queue.RemovePlayerFromQueue(c.playerID) {
		log.Printf(
			"Player %q removed from matchmaking queue after disconnect",
			c.playerID,
		)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.clients[c] {
		return
	}

	log.Println("Removing client:", c.id)
	delete(m.clients, c)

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
		log.Printf(
			"Cannot create session: player not connected (A=%s, B=%s, playerAFound=%t, playerBFound=%t)",
			playerAID,
			playerBID,
			playerA != nil,
			playerB != nil,
		)
		m.mu.Unlock()
		return false
	}

	if playerA == playerB {
		log.Printf(
			"Cannot create session: both player IDs resolve to the same client (%s)",
			playerAID,
		)
		m.mu.Unlock()
		return false
	}

	if playerA.session != nil {
		log.Printf(
			"Cannot create session: player %s already has session %s",
			playerAID,
			playerA.session.ID,
		)
		m.mu.Unlock()
		return false
	}

	if playerB.session != nil {
		log.Printf(
			"Cannot create session: player %s already has session %s",
			playerBID,
			playerB.session.ID,
		)
		m.mu.Unlock()
		return false
	}

	sessionID := newID()
	if sessionID == "" {
		log.Println("Cannot create session: failed to generate session ID")
		m.mu.Unlock()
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

	// Queue session-ready messages for both clients.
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

	m.mu.Unlock()

	log.Printf(
		"Session %s created successfully for %s and %s (game: %s)",
		sessionID,
		playerAID,
		playerBID,
		game,
	)

	playerA.closeAfterSend = true
	playerB.closeAfterSend = true

	// Notify the game server asynchronously.
	go func() {
		payload := CreateMatchRequest{
			ID:   sessionID,
			Game: game,
			Players: []string{
				playerAID,
				playerBID,
			},
		}

		body, err := json.Marshal(payload)
		if err != nil {
			log.Printf("Failed to encode match request: %v", err)
			return
		}

		url := os.Getenv(consts.SpillserverURL)
		log.Printf("Spillserver URL: %q", url)

		if url == "" {
			log.Printf(
				"Cannot notify game server: environment variable %q is empty",
				consts.SpillserverURL,
			)
			return
		}

		client := &http.Client{
			Timeout: 10 * time.Second,
		}

		req, err := http.NewRequest(
			http.MethodPost,
			url,
			bytes.NewReader(body),
		)
		if err != nil {
			log.Printf("Failed to create match request: %v", err)
			return
		}

		req.Header.Set("Content-Type", "application/json")

		resp, err := client.Do(req)
		if err != nil {
			log.Printf("Failed to call game server: %v", err)
			return
		}
		defer resp.Body.Close()

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			responseBody, readErr := io.ReadAll(resp.Body)
			if readErr != nil {
				log.Printf(
					"Game server returned status %s; failed to read response: %v",
					resp.Status,
					readErr,
				)
				return
			}

			log.Printf(
				"Game server returned status %s: %s",
				resp.Status,
				string(responseBody),
			)
			return
		}

		log.Printf(
			"Game server notified successfully for session %s",
			sessionID,
		)
	}()

	return true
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
			PlayerID:    player.id,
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
