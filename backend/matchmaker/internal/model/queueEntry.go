package model

import "time"

type QueueEntry struct {
	PlayerID string    `json:"player_id"`
	ELO      int       `json:"elo"`
	QueuedAt time.Time `json:"queued_at"`
}
