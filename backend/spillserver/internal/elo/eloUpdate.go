package elo

import (
	"context"
	"fmt"
	"log"

	_ "github.com/go-kivik/kivik/v4/couchdb"
)

type GameType string

const (
	GameTicTacToe  GameType = "ticTacToe"
	GameBattleship GameType = "battleship"
)

func gameElo(user *authUser, gameType GameType) (*GameElo, error) {
	switch gameType {
	case GameTicTacToe:
		return &user.UserElos.TicTacToe, nil
	case GameBattleship:
		return &user.UserElos.Battleship, nil
	default:
		return nil, fmt.Errorf("ukjent spilltype: %s", gameType)
	}
}

func (u *EloUpdater) getUser(ctx context.Context, username string) (*authUser, error) {
	var user authUser

	err := u.Users.Get(ctx, username).ScanDoc(&user)
	if err != nil {
		return nil, fmt.Errorf("kunne ikke hente bruker %s: %w", username, err)
	}

	return &user, nil
}

func (u *EloUpdater) saveUser(ctx context.Context, user *authUser) error {
	_, err := u.Users.Put(ctx, user.Username, user)
	if err != nil {
		return fmt.Errorf("kunne ikke lagre bruker %s: %w", user.Username, err)
	}

	return nil
}

// UpdateMatch oppdaterer Elo for riktig spilltype etter en fullført kamp.
func (u *EloUpdater) UpdateMatch(ctx context.Context, result MatchResult) (*EloChange, error) {
	gameType := GameType(result.Type)

	user1, err := u.getUser(ctx, result.Player1)
	if err != nil {
		return nil, err
	}

	user2, err := u.getUser(ctx, result.Player2)
	if err != nil {
		return nil, err
	}

	elo1, err := gameElo(user1, gameType)
	if err != nil {
		return nil, err
	}

	elo2, err := gameElo(user2, gameType)
	if err != nil {
		return nil, err
	}

	var actual1 float64

	switch result.Winner {
	case "player1":
		actual1 = 1.0
	case "player2":
		actual1 = 0.0
	case "draw":
		actual1 = 0.5
	default:
		return nil, fmt.Errorf("ugyldig vinner: %s", result.Winner)
	}

	newElo1, newGames1 := CalculateNewElo(
		elo1.Elo,
		elo2.Elo,
		elo1.GamesPlayed,
		actual1,
	)

	newElo2, newGames2 := CalculateNewElo(
		elo2.Elo,
		elo1.Elo,
		elo2.GamesPlayed,
		1.0-actual1,
	)

	log.Printf(
		"%s: %s %d -> %d, %s %d -> %d",
		gameType,
		user1.Username, elo1.Elo, newElo1,
		user2.Username, elo2.Elo, newElo2,
	)

	change := &EloChange{
		Player1Old: elo1.Elo,
		Player1New: newElo1,
		Player2Old: elo2.Elo,
		Player2New: newElo2,
	}

	elo1.Elo = newElo1
	elo1.GamesPlayed = newGames1

	elo2.Elo = newElo2
	elo2.GamesPlayed = newGames2

	if err := u.saveUser(ctx, user1); err != nil {
		return nil, err
	}

	if err := u.saveUser(ctx, user2); err != nil {
		return nil, err
	}

	return change, nil
}
