package consts

import "time"

// Start time, has to be var
var StartTime = time.Now()

// Enviroment keys
const (
	PortFromEnv = "PORT_FROM_ENV"
)

// URL Paths as constants (for easier debugging and switching between development and production environment)
const (
	DEFAULT_PATH  = "/"
	LOGIN_PATH    = "/api/login"
	REGISTER_PATH = "/api/register"
	PLAY_PATH     = "GET /play/{matchID}"
	QUEUE_PATH    = "GET /queue/{game}"
)
