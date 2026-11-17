package consts

import "time"

var StartTime = time.Now()

const (
	PortFromEnv = ""
)

// URL Paths as constants
const (
	DEFAULT_PATH  = "/"
	LOGIN_PATH    = "/api/login"
	LOGOUT_PATH   = "/api/logout"
	ME_PATH       = "/api/me"
	REGISTER_PATH = "/api/register"
	STATS_PATH    = "/api/statistics"
	GAMES_PATH    = "/api/games"
)

const (
	FRONTEND_LOGIN_PATH = "/login"
)

// CouchDB names
const (
	GamesDB = "games"
)
