package consts

import "time"

// Start time, has to be var
var StartTime = time.Now()

// Environment keys
const (
	PortFromEnv    = "PORT_FROM_ENV"
	BackendPortEnv = "BACKEND_PORT" // port the other services listen on (default 8080)

	CouchURLEnv      = "COUCHDB_URL" // host only, e.g. 10.0.0.20 (port 5984 is added)
	CouchUserEnv     = "COUCHDB_USER"
	CouchPasswordEnv = "COUCHDB_PASSWORD"

	DefaultBackendPort = "8080"
)

// URL paths as constants
const (
	DEFAULT_PATH  = "/"
	HEALTH_PATH   = "/healthcheck"
	LOGIN_PAGE    = "/login/" // served from site/login/index.html, this is not checked for auth
	API_PATH      = "/api/"   // everything using api goes to the business logic server
	LOGIN_PATH    = "/api/login"
	REGISTER_PATH = "/api/register"
	PLAY_PATH     = "GET /play/{matchID}"
	QUEUE_PATH    = "GET /queue/{game}"
)

// Static asset prefixes the login page needs before the user is logged in, in case of more we can add them here
var PublicStaticPaths = []string{"/login/", "/js/theme.js"}

// CouchDB names
const (
	SessionCookie = "sessionToken"

	UsersDB    = "brukere"
	SessionsDB = "sessions"
	ConfigDB   = "config"
	MatchesDB  = "matchlogg"

	ServersDoc = "servers" // config/servers
)
