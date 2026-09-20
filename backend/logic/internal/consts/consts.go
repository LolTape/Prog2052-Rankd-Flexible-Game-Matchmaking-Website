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
	REGISTER_PATH = "/api/register"
	ME_PATH = "/api/me"
)