package server

import "time"

type Session struct {
	Username  string    `json:"username"`
	ExpiryAt  time.Time `json:"expiryAt"`
	SessionId string    `json:"_id"`
	Rev       string    `json:"_rev,omitempty"`
}
