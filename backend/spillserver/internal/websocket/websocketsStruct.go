package websocket

import (
	"encoding/json"
	"sync"

	kivik "github.com/go-kivik/kivik/v4"
	"github.com/gorilla/websocket"
)

type Manager struct {
	// clients ClientList
	mu      sync.RWMutex
	clients map[*Client]bool
	session map[string]*Session
	waiting map[string]*Client // TODO: Remove and replace with actual matchmaking system, only for test purposes
	Users   *kivik.DB
}

// TODO: potential remove
type Room struct {
	ID      string
	Clients map[*Client]bool
}

type Client struct {
	id          string
	manager     *Manager
	connection  *websocket.Conn
	egress      chan []byte
	session     *Session
	playerIndex int
	cleanupOnce sync.Once
}

type Message struct {
	Type        string          `json:"type"`
	SessionID   string          `json:"sessionId,omitempty"`
	PlayerID    string          `json:"playerId,omitempty"`
	PlayerIndex int             `json:"playerIndex"`
	Game        string          `json:"game,omitempty"`
	Payload     json.RawMessage `json:"payload,omitempty"`
}

type Session struct {
	ID      string
	Game    string
	Players [2]*Client
}