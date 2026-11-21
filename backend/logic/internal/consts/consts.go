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
	PASSWORD_PATH = "/api/password"
	ACCOUNT_PATH  = "/api/account"
)

const (
	FRONTEND_LOGIN_PATH = "/login"
)

// CouchDB names
const (
	GamesDB = "games"
)

// Username and password lenghts
const (
	MinUsernameLength = 3
	MaxUsernameLength = 20

	MinPasswordLength = 8
	MaxPasswordLength = 20

	// bcrypt only accepts passwords up to 72 bytes and returns an error for anything longer.
	MaxPasswordBytes = 72
)
