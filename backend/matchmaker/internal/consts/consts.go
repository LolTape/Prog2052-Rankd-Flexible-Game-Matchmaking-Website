package consts

import (
	"time"
)

var StartTime = time.Now()

const (
	PortFromEnv = ""
)

// URL Paths as constants
const (
	DEFAULT_PATH           = "/"
	JOIN_QUEUE_PATH        = "/queue"
	GET_QUEUE_PATH         = "/queue"
	GET_MATCH_PATH         = "/match"
	REMOVE_FROM_QUEUE_PATH = "/queue/remove"
)
