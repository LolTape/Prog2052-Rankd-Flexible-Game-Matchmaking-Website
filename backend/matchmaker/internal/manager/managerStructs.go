package manager

import (
	"context"
	"encoding/json"
	"net/http"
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

	Servers    GameServers
	httpClient *http.Client
}

// GameServers picks the game servers for a game, see servers.Picker.
type GameServers interface {
	Candidates(ctx context.Context, game string) ([]string, error)
	MarkFailed(addr string)
	MarkOK(addr string)
}

type Client struct {
	id             string // Unique connection ID
	playerID       string // Actual player ID from your queue/authentication
	conn           *websocket.Conn
	manager        *Manager
	egress         chan []byte
	session        *Session
	playerIndex    int
	closeAfterSend bool
	closeOnce      sync.Once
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

type CreateMatchRequest struct {
	ID      string   `json:"id"`
	Game    string   `json:"game"`
	Players []string `json:"players"`
	// Address from config/servers, saved in the match document for the router
	Server string `json:"server"`
}
