package consts

import (
	"time"
)

var StartTime = time.Now()

const (
	PortFromEnv = "PORT"
)

// URL Paths as constants
const (
	DEFAULT_PATH           = "/"
	GET_QUEUE_PATH         = "/queue/get"
	REMOVE_FROM_QUEUE_PATH = "/queue/remove"
	GAME_QUEUE_PATH        = "/queue/{game}" // WebSocket for the queue of a game
)

// Rating for a game the player has not played. Same in logic and spillserver.
const StartingElo = 500

// CouchDB
const (
	ConfigDB   = "config"
	ServersDoc = "servers"
)

// Game server
const (
	MATCH_PATH        = "/match"
	GameServerTimeout = 3 * time.Second // then the next game server is tried
	ServerListTimeout = 3 * time.Second
)
