package couchdb

import "time"

// Session mirrors a document in the "sessions" database.
// The sessionToken cookie holds the _id of one of these.
type Session struct {
	SessionId string    `json:"_id"`
	Rev       string    `json:"_rev,omitempty"`
	Username  string    `json:"username"`
	ExpiryAt  time.Time `json:"expiryAt"`
}

// ServersConfig mirrors config/servers. Addresses include the port.
// Matchmaker[i] serves the game MatchmakerType[i].
// Spillserver[i] runs the game SpillserverType[i].
type ServersConfig struct {
	Routers         []string `json:"routers"`
	Matchmaker      []string `json:"matchmaker"`
	MatchmakerType  []string `json:"matchmakertype"`
	Spillserver     []string `json:"spillserver"`
	SpillserverType []string `json:"spillservertype"`
	Logikk          []string `json:"logikk"`
}

// Match mirrors a document in "matchlogg". The matchmaker creates it when two
// players are paired. Server is the spillserver that owns the match.
type Match struct {
	ID      string   `json:"_id"`
	Rev     string   `json:"_rev,omitempty"`
	Game    string   `json:"game"`
	Players []string `json:"players"`
	Server  string   `json:"server"` // "10.0.0.5" or "10.0.0.5:8080"
	Status  string   `json:"status"` // created | active | finished
}
