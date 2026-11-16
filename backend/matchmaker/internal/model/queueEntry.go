package model

import "time"

type QueueEntry struct {
	PlayerID string    `json:"player_id"`
	Game     string    `json:"game"`
	ELO      int       `json:"elo"`
	QueuedAt time.Time `json:"queued_at"`
}
