package websocket

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"github.com/gorilla/websocket"
	kivik "github.com/go-kivik/kivik/v4"
)

// The game server has a manager that is dedicated for managing websockets

// Takes http request and upgrades it's conenction from http requests to websocket
var (
	websocketUpgrader = websocket.Upgrader {
		// variables for keeping packages at an ok size
		ReadBufferSize: 1024,
		WriteBufferSize: 1024,

	}
)

func NewManager(users *kivik.DB, matches *kivik.DB) *Manager{
	return &Manager{
		clients: make(map[*Client]bool),	// Create the client list whenever we create a manager to avoid nullpoint exception
		session: make(map[string]*Session),
		waiting: make(map[string]*Client), // TODO: To be removed once matchmaking is in place
		Users:   users,
		players: make(map[string]*Client),
		Matches: matches,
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
	return hex.EncodeToString(b);
}

// Handler that upgrades from http to websocket
func (m *Manager) ServeWS(w http.ResponseWriter, r *http.Request) {
	log.Println("new connection attempt")

	// upgrades the regular http request into a websocket
	conn, err := websocketUpgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println(err)
		return
	}

	log.Println("new connection successful")

	client := NewClient(conn, m)
	m.addClient(client)

	// Start client processes
	go client.readMessages()
	go client.writeMessages()
	
}


func (m *Manager) addClient(client *Client) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.clients[client] = true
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
		opponentIndex := 1 - c.playerIndex
		opponent := session.Players[opponentIndex]

		delete(m.session, session.ID)

		// I tilfellet en player forlater midt i spillet
		if opponent != nil && m.clients[opponent] {
			opponent.session = nil
			m.send(opponent, Message{
				Type: "session.opponent_disconnected",
				SessionID: session.ID,
			})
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
	case c.egress <- data:	// Sender meldingen en og en om gangen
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
	// TODO: Muligens slett session.join siden den skal overtas av matchmaker
	case "session.join":
		if msg.Game == "" {
			return
		}
		m.joinSession(c, msg.Game)

	case "game.message", "chat.message":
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
	session := &Session {
		ID: newID(),
		Game: game,
		Players: [2]*Client{opponent, c},
	}

	// Setter session slik at vi kan tracke session og meldingene
	m.session[session.ID] = session 	// Registrer session
	
	// Oppdater begge clientene til å ha samme session
	opponent.session = session		
	opponent.playerIndex = 0
	c.session = session
	c.playerIndex = 1

	// Send informasjon om clientene slik at frontend kan viderebruke det.
	for index, player := range session.Players {
		log.Printf("Sending session.ready: client=%s index = %d session = %s", player.id, index, session.ID)
		m.send(player, Message{
			Type: "session.ready",
			SessionID: session.ID,
			PlayerID: player.id,
			PlayerIndex: index,
			Game: game,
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
		Type: msg.Type,
		SessionID: session.ID,
		PlayerID: c.id,
		PlayerIndex: c.playerIndex,
		Payload: msg.Payload,
	})
}

