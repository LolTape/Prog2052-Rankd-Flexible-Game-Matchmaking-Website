package queue

import "github.com/go-kivik/kivik/v4"

type Queue struct {
	Players []string
}

type JoinQueueRequest struct {
	PlayerID string `json:"player_id"`
}

type Handler struct {
	DB *kivik.DB
}

type QueueEntry struct {
	PlayerID string
	ELO      int
}
