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
	JOIN_QUEUE_PATH        = "/queue/join"
	GET_QUEUE_PATH         = "/queue/get"
	REMOVE_FROM_QUEUE_PATH = "/queue/remove"
)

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
