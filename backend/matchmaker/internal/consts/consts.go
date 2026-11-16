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
	GET_MATCH_PATH         = "/queue/match"
	REMOVE_FROM_QUEUE_PATH = "/queue/remove"
	TicTacToePath          = "/queue/ticTacToe"
	BattleShipPath         = "/queue/battleship"
)

const SpillserverURL = "SpillserverURL"
