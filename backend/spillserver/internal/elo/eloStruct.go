package elo

import (
	kivik "github.com/go-kivik/kivik/v4"
)

type MatchResult struct {
	Type          string `json:"type"`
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
}

type authUser struct {
	Username string  `json:"username"`
	Password string  `json:"password"`
	UserElos EloList `json:"userelos"`
	Rev      string  `json:"_rev"`
}

type EloList struct {
	TicTacToe  GameElo `json:"ticTacToe"`
	Battleship GameElo `json:"battleship"`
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
