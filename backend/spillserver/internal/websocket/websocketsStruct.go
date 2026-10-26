package websocket

import (
	"encoding/json"
	"sync"

	kivik "github.com/go-kivik/kivik/v4"
	"github.com/gorilla/websocket"
)

type Manager struct {
	// clients ClientList
	mu             sync.RWMutex
	clients        map[*Client]bool
	session        map[string]*Session
	sessionChanged map[string]chan struct{}
	sessionWaiters map[string]int
	waiting        map[string]*Client // TODO: Remove and replace with actual matchmaking system, only for test purposes
	Users          *kivik.DB
	Matches        *kivik.DB
	players        map[string]*Client
}

// TODO: potential remove
type Room struct {
	ID      string
	Clients map[*Client]bool
}

type Client struct {
	id          string
	username    string
	manager     *Manager
	connection  *websocket.Conn
	egress      chan []byte
	session     *Session
	playerIndex int
	cleanupOnce sync.Once
}

type Message struct {
	Type           string          `json:"type"`
	SessionID      string          `json:"sessionId,omitempty"`
	PlayerID       string          `json:"playerId,omitempty"`
	PlayerIndex    int             `json:"playerIndex"`
	PlayerUsername string          `json:"playerUsername"`
	Opponent       string          `json:"opponent"`
	Game           string          `json:"game,omitempty"`
	Payload        json.RawMessage `json:"payload,omitempty"`
}

type Session struct {
	ID        string
	Game      string
	PlayerIDs [2]string
	Players   [2]*Client
	Started   bool
	Finished  bool
}

type CreateMatchRequest struct {
	ID      string   `json:"id"`
	Game    string   `json:"game"` // Game name
	Players []string `json:"players"`
}

type MatchDocument struct {
	ID      string   `json:"_id"`
	Rev     string   `json:"_rev,omitempty"`
	Game    string   `json:"game"`
	Players []string `json:"players"`
	Status  string   `json:"status"`
	Server  string   `json:"server"`
	Winner  string   `json:"winner,omitempty"`
}

// { "_id": "<matchID>", "game": "TicTacToe", "players": ["alice", "bob"], "server": "10.0.0.5", "status": "created" }
