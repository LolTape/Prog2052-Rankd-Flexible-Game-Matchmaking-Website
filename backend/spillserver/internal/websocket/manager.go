package websocket

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"time"

	kivik "github.com/go-kivik/kivik/v4"
	"github.com/gorilla/websocket"
)

const sessionCreationWait = 15 * time.Second

// The game server has a manager that is dedicated for managing websockets

// Takes http request and upgrades it's conenction from http requests to websocket
var (
	websocketUpgrader = websocket.Upgrader{
		// variables for keeping packages at an ok size
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
	}
)

func NewManager(users *kivik.DB, matches *kivik.DB) *Manager {
	return &Manager{
		clients:        make(map[*Client]bool), // Create the client list whenever we create a manager to avoid nullpoint exception
		session:        make(map[string]*Session),
		sessionChanged: make(map[string]chan struct{}),
		sessionWaiters: make(map[string]int),
		waiting:        make(map[string]*Client), // TODO: To be removed once matchmaking is in place
		Users:          users,
		players:        make(map[string]*Client),
		Matches:        matches,
	}
}

// Function to create new ID
// TODO: Kan muligens erstatte med UUID som i autentisering
// TODO: Ensure that two ids are not the same
func newID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		log.Println(err)
		return ""
	}
	return hex.EncodeToString(b)
}

// Handler that upgrades from http to websocket
func (m *Manager) ServeWS(w http.ResponseWriter, r *http.Request) {
	log.Println("new connection attempt")

	matchID := r.PathValue("matchID")
	username := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if matchID == "" {
		http.Error(w, "Match ID is required", http.StatusBadRequest)
		return
	}
	if username == "" {
		http.Error(w, "Authenticated user identity is required", http.StatusUnauthorized)
		return
	}
	if status, message := m.waitForSession(r, matchID, username); status != 0 {
		http.Error(w, message, status)
		return
	}

	// upgrades the regular http request into a websocket
	conn, err := websocketUpgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println(err)
		return
	}

	client := NewClient(conn, m)
	if status, message := m.attachClient(client, matchID, username); status != 0 {
		log.Printf("Rejecting WebSocket for match %s and user %s: %s", matchID, username, message)
		_ = conn.WriteControl(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.ClosePolicyViolation, message),
			time.Now().Add(time.Second),
		)
		_ = conn.Close()
		return
	}

	log.Printf("WebSocket connected: match=%s user=%s", matchID, username)

	// Start client processes
	go client.readMessages()
	go client.writeMessages()

}

func (m *Manager) waitForSession(r *http.Request, matchID, username string) (int, string) {
	timer := time.NewTimer(sessionCreationWait)
	defer timer.Stop()

	var changed chan struct{}
	waiting := false
	for {
		m.mu.Lock()
		session := m.session[matchID]
		if session != nil {
			playerIndex := sessionPlayerIndex(session, username)
			if playerIndex < 0 {
				m.mu.Unlock()
				m.releaseSessionWaiter(matchID, changed, waiting)
				return http.StatusForbidden, "User is not a player in this match"
			}
			if client := session.Players[playerIndex]; client != nil && m.clients[client] {
				m.mu.Unlock()
				m.releaseSessionWaiter(matchID, changed, waiting)
				return http.StatusConflict, "User is already connected to this match"
			}
			if client := m.players[username]; client != nil && m.clients[client] {
				m.mu.Unlock()
				m.releaseSessionWaiter(matchID, changed, waiting)
				return http.StatusConflict, "User already has an active game connection"
			}
			m.mu.Unlock()
			m.releaseSessionWaiter(matchID, changed, waiting)
			return 0, ""
		}

		if changed == nil {
			changed = m.sessionChanged[matchID]
			if changed == nil {
				changed = make(chan struct{})
				m.sessionChanged[matchID] = changed
			}
		}
		if !waiting {
			m.sessionWaiters[matchID]++
			waiting = true
		}
		m.mu.Unlock()

		select {
		case <-changed:
		case <-timer.C:
			m.releaseSessionWaiter(matchID, changed, waiting)
			log.Printf("Timed out waiting for pending match %s", matchID)
			return http.StatusNotFound, "Match was not created"
		case <-r.Context().Done():
			m.releaseSessionWaiter(matchID, changed, waiting)
			return http.StatusRequestTimeout, "Connection request was cancelled"
		}
	}
}

func (m *Manager) releaseSessionWaiter(matchID string, changed chan struct{}, waiting bool) {
	if !waiting {
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.sessionWaiters[matchID]--
	if m.sessionWaiters[matchID] == 0 {
		delete(m.sessionWaiters, matchID)
		if m.session[matchID] == nil && m.sessionChanged[matchID] == changed {
			delete(m.sessionChanged, matchID)
		}
	}
}

func (m *Manager) attachClient(client *Client, matchID, username string) (int, string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	session := m.session[matchID]
	if session == nil {
		return http.StatusNotFound, "Match was not created"
	}

	playerIndex := sessionPlayerIndex(session, username)
	if playerIndex < 0 {
		return http.StatusForbidden, "User is not a player in this match"
	}
	if existing := session.Players[playerIndex]; existing != nil && m.clients[existing] {
		return http.StatusConflict, "User is already connected to this match"
	}
	if existing := m.players[username]; existing != nil && m.clients[existing] {
		return http.StatusConflict, "User already has an active game connection"
	}

	client.username = username
	client.session = session
	client.playerIndex = playerIndex
	m.clients[client] = true
	m.players[username] = client
	session.Players[playerIndex] = client

	if session.Players[0] != nil && session.Players[1] != nil &&
		m.clients[session.Players[0]] && m.clients[session.Players[1]] {
		session.Started = true
		for index, player := range session.Players {
			m.send(player, Message{
				Type:           "session.ready",
				SessionID:      session.ID,
				PlayerID:       player.id,
				PlayerIndex:    index,
				PlayerUsername: player.username,
				Opponent:       session.Players[1-index].username,
				Game:           session.Game,
			})
		}
	} else {
		m.send(client, Message{
			Type:      "session.waiting",
			SessionID: session.ID,
		})
	}

	return 0, ""
}

func sessionPlayerIndex(session *Session, username string) int {
	for index, playerID := range session.PlayerIDs {
		if playerID == username {
			return index
		}
	}
	return -1
}

func (m *Manager) removeClient(c *Client) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.clients[c] {
		return
	}

	log.Println("Removing client: ", c.id)

	// Burde håndteres senere av matchmaker, for den sletter folk fra Kø
	delete(m.clients, c)

	if m.players[c.username] == c {
		delete(m.players, c.username)
	}

	for game, waitingClient := range m.waiting {
		if waitingClient == c {
			delete(m.waiting, game)
		}
	}

	session := c.session
	c.session = nil

	if session != nil {
		session.Players[c.playerIndex] = nil

		if !session.Started {
			delete(m.session, session.ID)
			opponent := session.Players[1-c.playerIndex]
			if opponent != nil && m.clients[opponent] {
				opponent.session = nil
				m.send(opponent, Message{
					Type:      "session.opponent_disconnected",
					SessionID: session.ID,
				})
			}
		} else if session.Finished {
			delete(m.session, session.ID)
		} else {
			opponentIndex := 1 - c.playerIndex
			opponent := session.Players[opponentIndex]
			delete(m.session, session.ID)

			// I tilfellet en player forlater midt i spillet
			if opponent != nil && m.clients[opponent] {
				opponent.session = nil
				m.send(opponent, Message{
					Type:      "session.opponent_disconnected",
					SessionID: session.ID,
				})
			}
		}
	}
	close(c.egress)
}

// Funksjonen som encoder kode og sender det
func (m *Manager) send(c *Client, msg Message) {
	data, err := json.Marshal(msg)
	if err != nil {
		log.Println("marshal message", err)
		return
	}

	select {
	case c.egress <- data: // Sender meldingen en og en om gangen
	default:
		log.Println("client ougoing queue is full")
	}
}

// Decoder meldingen og relayer den til tilsvarende funksjon
func (m *Manager) handleMessage(c *Client, data []byte) {
	var msg Message
	if err := json.Unmarshal(data, &msg); err != nil {
		log.Println("invalid client message: ", err)
		return
	}

	switch msg.Type {
	case "session.join":
		if msg.Game == "" {
			return
		}
		m.joinSession(c, msg.Game)

	case "chat.message":
		escaped, err := escapeChatPayload(msg.Payload)
		if err != nil {
			log.Println("invalid chat payload: ", err)
			return
		}
		msg.Payload = escaped
		m.relay(c, msg)

	case "game.message":
		m.relay(c, msg)

	case "player.register":
		if msg.PlayerID == "" {
			return
		}
		if !m.registerPlayer(c, msg.PlayerID) {
			log.Println("Player registration rejected")
		}
		
	default:
		log.Println("Unknown message type: ", msg.Type)
	}
}

func (m *Manager) registerPlayer(c *Client, username string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.clients[c] || username == "" {
		return false
	}

	// Reject duplicate active usernames.
	if existing := m.players[username]; existing != nil &&
		existing != c && m.clients[existing] {
		return false
	}

	// Don't let one connection register multiple usernames.
	if c.username != "" && c.username != username {
		return false
	}

	c.username = username
	m.players[username] = c

	return true
}

func (m *Manager) joinSession(c *Client, game string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.clients[c] || c.session != nil {
		return
	}

	// Brukeren venter for en annen bruker før spillet skal starte
	opponent := m.waiting[game]
	//TODO: Skal fjernes med matchmaker evt.
	// Hvis det er ingen client, eller client som venter er den som er her, eller clienten ikke er registrert lenger
	if opponent == nil || opponent == c || !m.clients[opponent] {
		m.waiting[game] = c
		m.send(c, Message{Type: "session.waiting"})
		return
	}

	// Fjern nåværende kø med de to spillere
	delete(m.waiting, game)

	// Starter en session med de to spillere
	session := &Session{
		ID:        newID(),
		Game:      game,
		Players:   [2]*Client{opponent, c},
		PlayerIDs: [2]string{opponent.username, c.username},
		Started:   true,
	}

	// Setter session slik at vi kan tracke session og meldingene
	m.session[session.ID] = session // Registrer session

	// Oppdater begge clientene til å ha samme session
	opponent.session = session
	opponent.playerIndex = 0
	c.session = session
	c.playerIndex = 1

	// Send informasjon om clientene slik at frontend kan viderebruke det.
	for index, player := range session.Players {
		log.Printf("Sending session.ready: client=%s index = %d session = %s", player.id, index, session.ID)
		m.send(player, Message{
			Type:           "session.ready",
			SessionID:      session.ID,
			PlayerID:       player.id,
			PlayerIndex:    index,
			PlayerUsername: player.username,
			Opponent:       session.Players[1-index].username,
			Game:           game,
		})
	}
}

// Håndterer kommunikasjon mellom de to clients
func (m *Manager) relay(c *Client, msg Message) {
	m.mu.Lock()
	defer m.mu.Unlock()

	session := c.session
	if !m.clients[c] || session == nil {
		log.Println("ERROR SESSION")
		return
	}

	opponentIndex := 1 - c.playerIndex // Bytt mellom spillere (0 og 1)
	opponent := session.Players[opponentIndex]

	// Hvis klienten ikke eksisterer eller om den ikke er registrert lenger i manager
	if opponent == nil || !m.clients[opponent] {
		log.Println("Missing client/opponent")
		return
	}

	m.send(opponent, Message{
		Type:        msg.Type,
		SessionID:   session.ID,
		PlayerID:    c.id,
		PlayerIndex: c.playerIndex,
		Payload:     msg.Payload,
	})
}
