package stats

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"logic/internal/auth"
	"net/http"
	"strings"
	"time"

	"github.com/go-kivik/kivik/v4"
)

type Handler struct {
	Db         *kivik.DB
	Sessions   *kivik.DB
	Matchlogg  *kivik.DB
	Auth       auth.Handler
	Statistikk *kivik.DB
}

const statsPageSize = 100

// Returns a user's match history
func (h *Handler) UserStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Invalid request method", http.StatusMethodNotAllowed)
		return
	}

	// Get the current user's session
	session, err := h.Auth.GetSession(r)
	if err != nil {
		http.Error(w, "Not authenticated", http.StatusUnauthorized)
		return
	}
	playerID := session.Username

	gameID := strings.TrimSpace(r.URL.Query().Get("game_id"))
	if gameID == "" {
		http.Error(w, "game_id is required", http.StatusBadRequest)
		return
	}

	// Fetch all matches
	matches := make([]MatchStats, 0)
	wins := 0
	bookmark := ""
	for {
		// We use this query such that CouchDB can return all data containing the gameID for a player
		query := map[string]interface{}{
			"selector": map[string]interface{}{
				"game": gameID,
				"players": map[string]interface{}{
					"$elemMatch": map[string]interface{}{
						"$eq": playerID,
					},
				},
			},
			"limit": statsPageSize,
		}
		if bookmark != "" {
			query["bookmark"] = bookmark
		}

		rows := h.Statistikk.Find(r.Context(), query)
		pageCount := 0
		for rows.Next() {
			pageCount++
			var match Match
			if err := rows.ScanDoc(&match); err != nil {
				rows.Close()
				log.Println("Failed to scan match:", err)
				http.Error(w, "Failed to read match history", http.StatusInternalServerError)
				return
			}

			if match.Status != "finished" || len(match.Players) != 2 {
				continue
			}
			playerIndex := -1
			for i, id := range match.Players {
				if id == playerID {
					playerIndex = i
					break
				}
			}
			// Player is not yet found
			if playerIndex == -1 {
				continue
			}

			result := ""
			switch match.Winner {
			case "player1":
				if playerIndex == 0 {
					result = "win"
					wins++
				} else {
					result = "loss"
				}
			case "player2":
				if playerIndex == 1 {
					result = "win"
					wins++
				} else {
					result = "loss"
				}
			case "draw":
				result = "draw"
			default:
				log.Printf("Skipping match %s with unknown winner %q", match.ID, match.Winner)
				continue
			}

			var userElo *EloChange
			if playerIndex == 1 {
				userElo = newEloChange(match.Player2OldElo, match.Player2NewElo)
			} else {
				userElo = newEloChange(match.Player1OldElo, match.Player1NewElo)
			}

			matches = append(matches, MatchStats{
				MatchID:       match.ID,
				Opponent:      match.Players[1-playerIndex],
				Result:        result,
				Player1NewElo: eloValue(match.Player1NewElo),
				Player1OldElo: eloValue(match.Player1OldElo),
				Player2NewElo: eloValue(match.Player2NewElo),
				Player2OldElo: eloValue(match.Player2OldElo),
				UserElo:       userElo,
			})
		}

		if err := rows.Err(); err != nil {
			rows.Close()
			log.Println("Failed to retrieve matches:", err)
			http.Error(w, "Failed to retrieve matches", http.StatusInternalServerError)
			return
		}

		if pageCount < statsPageSize {
			break
		}

		metadata, err := rows.Metadata()
		if err != nil {
			log.Println("Failed to retrieve match query metadata:", err)
			http.Error(w, "Failed to retrieve matches", http.StatusInternalServerError)
			return
		}
		if metadata.Bookmark == "" || metadata.Bookmark == bookmark {
			log.Println("CouchDB did not provide a new bookmark for the next statistics page")
			http.Error(w, "Failed to retrieve all matches", http.StatusInternalServerError)
			return
		}
		bookmark = metadata.Bookmark
	}

	totalGames := len(matches)

	winrate := 0.0
	if totalGames > 0 {
		winrate = float64(wins) / float64(totalGames)
	}

	response := StatsResponse{
		GameId:           gameID,
		WinRate:          winrate,
		TotalGamesPlayed: totalGames,
		Matches:          matches,
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		log.Println("Failed to encode stats response:", err)
	}
}

// Finds if old and/or new ELO is valid or not
func newEloChange(oldElo, newElo *int) *EloChange {
	if oldElo == nil || newElo == nil {
		return nil
	}
	return &EloChange{Old: *oldElo, New: *newElo}
}

// Converts a pointer value to an int to preserve the fields integer shape.
func eloValue(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

// Removes finished games from matchlogg and moves it to statistikk db
func (h *Handler) ArchiveMatch(ctx context.Context) error {
	query := map[string]interface{}{
		"selector": map[string]interface{}{
			"status": "finished",
		},
	}

	rows := h.Matchlogg.Find(ctx, query)
	defer rows.Close()

	for rows.Next() {
		// A map and not a Match, so the whole document is moved
		var match map[string]interface{}
		if err := rows.ScanDoc(&match); err != nil {
			return fmt.Errorf("scan finished match: %w", err)
		}

		if status, _ := match["status"].(string); status != "finished" {
			continue
		}

		id, _ := match["_id"].(string)
		rev, _ := match["_rev"].(string)
		if id == "" {
			return fmt.Errorf("finished match without an _id")
		}

		if err := h.SaveToStatistikk(ctx, id, match); err != nil {
			return fmt.Errorf("save match %s to statistikk: %w", id, err)
		}
		if err := h.DeleteFromMatchlog(ctx, id, rev); err != nil {
			return fmt.Errorf("delete match %s from matchlogg: %w", id, err)
		}
		log.Println("Archived match: ", id)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate through Matchlogg: %w", err)
	}
	return nil
}

// Helper function that saves a finished match to statistikk db
func (h *Handler) SaveToStatistikk(ctx context.Context, id string, match map[string]interface{}) error {
	var archived Match
	err := h.Statistikk.Get(ctx, id).ScanDoc(&archived)
	if err == nil {
		return nil
	}
	if kivik.HTTPStatus(err) != http.StatusNotFound {
		return fmt.Errorf("check archived match %s: %w", id, err)
	}

	// A CouchDB revision is scoped to its database.
	copied := make(map[string]interface{}, len(match))
	for field, value := range match {
		if field != "_rev" {
			copied[field] = value
		}
	}

	if _, err := h.Statistikk.Put(ctx, id, copied); err != nil {
		// Another archive attempt may have created the target after the lookup.
		var archived Match
		if getErr := h.Statistikk.Get(ctx, id).ScanDoc(&archived); getErr == nil {
			return nil
		}
		return fmt.Errorf("put archived match %s: %w", id, err)
	}

	return nil
}

// Helper function that deletes a finished match from matchlogg
func (h *Handler) DeleteFromMatchlog(ctx context.Context, id string, rev string) error {
	_, err := h.Matchlogg.Delete(ctx, id, rev)
	if err != nil {
		log.Println("Unable to delete match from Matchlogg", err)
		return err
	}

	return nil
}

func (h *Handler) StartArchiveMatch(ctx context.Context) {
	if err := h.ArchiveMatch(ctx); err != nil {
		log.Println("Initial match archive failed:", err)
	}

	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	// We use select since we are using goroutine, as it checks if the
	// channel (ticker.C) is ready to send or receive data
	for {
		select {
		case <-ticker.C:
			err := h.ArchiveMatch(ctx)
			if err != nil {
				log.Println("Archive moving form matchlogg to statistikk error: ", err)
			}
		case <-ctx.Done():
			return
		}
	}
}
