package elo

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"

	kivik "github.com/go-kivik/kivik/v4"
)

// A map and not a struct, so no fields are lost when the user is saved.
type userDocument map[string]interface{}

const (
	ratingsField     = "userelos"
	eloField         = "elo"
	gamesPlayedField = "gamesPlayed"
)

func (u *EloUpdater) users() userDB {
	if u.db != nil {
		return u.db
	}
	return u.Users
}

func (u *EloUpdater) getUser(ctx context.Context, username string) (userDocument, error) {
	var user userDocument

	err := u.users().Get(ctx, username).ScanDoc(&user)
	if err != nil {
		return nil, fmt.Errorf("kunne ikke hente bruker %s: %w", username, err)
	}

	return user, nil
}

func (u *EloUpdater) saveUser(ctx context.Context, username string, user userDocument) error {
	_, err := u.users().Put(ctx, username, user)
	if err != nil {
		return fmt.Errorf("kunne ikke lagre bruker %s: %w", username, err)
	}

	return nil
}

// A player without a rating for the game starts at StartingElo.
func ratingOf(user userDocument, game string) GameElo {
	ratings, _ := user[ratingsField].(map[string]interface{})
	entry, ok := ratings[game].(map[string]interface{})
	if !ok {
		return GameElo{Elo: StartingElo}
	}

	rating := GameElo{Elo: StartingElo}
	if elo, ok := entry[eloField].(float64); ok {
		rating.Elo = int(elo)
	}
	if games, ok := entry[gamesPlayedField].(float64); ok {
		rating.GamesPlayed = int(games)
	}
	return rating
}

// setRating changes the rating for one game and nothing else.
func setRating(user userDocument, game string, rating GameElo) {
	ratings, ok := user[ratingsField].(map[string]interface{})
	if !ok {
		ratings = make(map[string]interface{})
		user[ratingsField] = ratings
	}

	entry, ok := ratings[game].(map[string]interface{})
	if !ok {
		entry = make(map[string]interface{})
		ratings[game] = entry
	}

	entry[eloField] = rating.Elo
	entry[gamesPlayedField] = rating.GamesPlayed
}

// 1.0 = seier, 0.5 = uavgjort, 0.0 = tap
func scoreOfPlayer1(winner string) (float64, error) {
	switch winner {
	case "player1":
		return 1.0, nil
	case "player2":
		return 0.0, nil
	case "draw":
		return 0.5, nil
	default:
		return 0, fmt.Errorf("ugyldig vinner: %s", winner)
	}
}

func ValidWinner(winner string) bool {
	_, err := scoreOfPlayer1(winner)
	return err == nil
}

func afterMatch(current GameElo, opponentElo int, score float64) GameElo {
	newElo, newGames := CalculateNewElo(current.Elo, opponentElo, current.GamesPlayed, score)
	return GameElo{Elo: newElo, GamesPlayed: newGames}
}

// updateRating saves the new rating. If someone else saved the user in
// between (409), the user is read again and it is tried once more.
func (u *EloUpdater) updateRating(
	ctx context.Context,
	username string,
	user userDocument,
	game string,
	opponentElo int,
	score float64,
) (before GameElo, after GameElo, err error) {
	for attempt := 1; ; attempt++ {
		before = ratingOf(user, game)
		after = afterMatch(before, opponentElo, score)
		setRating(user, game, after)

		err = u.saveUser(ctx, username, user)
		if err == nil {
			return before, after, nil
		}
		if kivik.HTTPStatus(err) != http.StatusConflict || attempt == 2 {
			return before, after, err
		}

		user, err = u.getUser(ctx, username)
		if err != nil {
			return before, after, err
		}
	}
}

// UpdateMatch oppdaterer Elo for riktig spilltype etter en fullført kamp.
func (u *EloUpdater) UpdateMatch(ctx context.Context, result MatchResult) (*EloChange, error) {
	game := strings.TrimSpace(result.Type)
	if game == "" {
		return nil, errors.New("ukjent spilltype: kampen mangler spilltype")
	}

	score1, err := scoreOfPlayer1(result.Winner)
	if err != nil {
		return nil, err
	}

	if result.Player1 == result.Player2 {
		return nil, fmt.Errorf("ugyldige spillere: %s kan ikke spille mot seg selv", result.Player1)
	}

	user1, err := u.getUser(ctx, result.Player1)
	if err != nil {
		return nil, err
	}

	user2, err := u.getUser(ctx, result.Player2)
	if err != nil {
		return nil, err
	}

	// Begge regnes ut fra ratingene før kampen
	opponentOf1 := ratingOf(user2, game).Elo
	opponentOf2 := ratingOf(user1, game).Elo

	old1, new1, err := u.updateRating(ctx, result.Player1, user1, game, opponentOf1, score1)
	if err != nil {
		return nil, err
	}

	old2, new2, err := u.updateRating(ctx, result.Player2, user2, game, opponentOf2, 1.0-score1)
	if err != nil {
		return nil, err
	}

	log.Printf(
		"%s: %s %d -> %d, %s %d -> %d",
		game,
		result.Player1, old1.Elo, new1.Elo,
		result.Player2, old2.Elo, new2.Elo,
	)

	return &EloChange{
		Player1Old: old1.Elo,
		Player1New: new1.Elo,
		Player2Old: old2.Elo,
		Player2New: new2.Elo,
	}, nil
}
