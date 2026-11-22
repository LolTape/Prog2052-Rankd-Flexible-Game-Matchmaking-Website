package queue

import "github.com/go-kivik/kivik/v4"

type Queue struct {
	Players []string
}

type Handler struct {
	DB       *kivik.DB
	Notifier MatchNotifier
}

type MatchNotifier interface {
	CreateMatchedSession(
		playerAID string,
		playerBID string,
		game string,
	) bool
}
