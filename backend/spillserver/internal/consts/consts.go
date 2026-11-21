package consts

import "time"

var StartTime = time.Now()

const (
	PortFromEnv    = "PORT"
	DefaultPort    = "8080"
	AddressFromEnv = "SPILLSERVER_IP" // used when the matchmaker sends no address
)

// URL Paths as constants
const (
	DEFAULT_PATH = "/"
	PLAY_PATH    = "/play/{matchID}"
	MATCH_PATH   = "/match"
)
