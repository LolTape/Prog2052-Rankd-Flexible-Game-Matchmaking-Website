package elo

import (
	"context"

	kivik "github.com/go-kivik/kivik/v4"
)

// Rating for a game the player has not played. Same in logic and matchmaker.
const StartingElo = 500

type MatchResult struct {
	Type          string `json:"type"`   // game id
	Winner        string `json:"winner"` // "player1", "player2" eller "draw"
	Player1       string `json:"player1"`
	Player2       string `json:"player2"`
	Player1NewElo int    `json:"player1NewElo"`
	Player2NewElo int    `json:"player2NewElo"`
	Player1OldElo int    `json:"player1OldElo"`
	Player2OldElo int    `json:"player2OldElo"`
}

type EloUpdater struct {
	Users *kivik.DB

	db userDB // replaces Users in tests
}

type userDB interface {
	Get(ctx context.Context, docID string, options ...kivik.Option) *kivik.Document
	Put(ctx context.Context, docID string, doc interface{}, options ...kivik.Option) (string, error)
}

type GameElo struct {
	Elo         int `json:"elo"`
	GamesPlayed int `json:"gamesPlayed"`
}

type EloChange struct {
	Player1Old int
	Player1New int
	Player2Old int
	Player2New int
}
