package manager

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"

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
func (m *Manager) ServeWS(w http.ResponseWriter, r *http.Request) {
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

	log.Println("WebSocket connected for player:", playerID)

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

	// The client write loop should also be able to terminate
	// when the connection closes. Coordinate channel closure
	// with your Client implementation to avoid double-closing.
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

// CreateMatchedSession connects the existing HTTP matchmaker
// to the WebSocket manager.
//
// IMPORTANT: This assumes Client.id is the player ID used by
// your queue. If it is a connection ID, add a separate playerID
// field and look up clients using that field.
func (m *Manager) CreateMatchedSession(
	playerAID string,
	playerBID string,
	game string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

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
			"Cannot create session: player not connected (A=%s, B=%s)",
			playerAID,
			playerBID,
		)
		return false
	}

	if playerA == playerB ||
		playerA.session != nil ||
		playerB.session != nil {
		return false
	}

	sessionID := newID()
	if sessionID == "" {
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

	return true
}

// handleMessage decodes incoming messages and routes them.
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

// joinSession supports the original WebSocket-based matchmaking flow.
// If your HTTP matchmaker is authoritative, you can remove this method
// and let CreateMatchedSession create sessions instead.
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

// relay forwards game or chat messages to the opponent.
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

// Ensure the queue package's MatchNotifier interface is implemented.
var _ interface {
	CreateMatchedSession(string, string, string) bool
} = (*Manager)(nil)
