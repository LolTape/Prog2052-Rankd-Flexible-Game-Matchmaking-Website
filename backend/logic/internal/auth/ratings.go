package auth

import (
	"context"
	"strings"
)

// Rating for a game the user has not played. Same in spillserver and matchmaker.
const startingElo = 500

// gameIDs returns the id of every game in the games database.
func (h *Handler) gameIDs(ctx context.Context) ([]string, error) {
	if h.Games == nil {
		return nil, nil
	}

	rows := h.Games.AllDocs(ctx)
	defer rows.Close()

	var ids []string
	for rows.Next() {
		id, err := rows.ID()
		if err != nil {
			return nil, err
		}

		// Design documents are not games
		if strings.HasPrefix(id, "_design/") {
			continue
		}

		ids = append(ids, id)
	}

	return ids, rows.Err()
}

func startingRatings(games []string) map[string]GameElo {
	ratings := make(map[string]GameElo, len(games))
	for _, game := range games {
		ratings[game] = GameElo{Elo: startingElo}
	}
	return ratings
}

// withMissingGames fills in startingElo for games the user has no rating in.
// Nothing is saved, the game server saves the rating after the first match.
func withMissingGames(ratings map[string]GameElo, games []string) map[string]GameElo {
	all := make(map[string]GameElo, len(ratings)+len(games))
	for game, rating := range ratings {
		all[game] = rating
	}
	for _, game := range games {
		if _, ok := all[game]; !ok {
			all[game] = GameElo{Elo: startingElo}
		}
	}
	return all
}
