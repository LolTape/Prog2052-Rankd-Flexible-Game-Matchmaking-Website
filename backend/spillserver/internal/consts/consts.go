package consts

import "time"

var StartTime = time.Now()

const (
	PortFromEnv = ""
)

// URL Paths as constants
const (
	DEFAULT_PATH  = "/"
	PLAY_PATH = "/play/{matchID}"
	MATCH_PATH = "/match"

)
