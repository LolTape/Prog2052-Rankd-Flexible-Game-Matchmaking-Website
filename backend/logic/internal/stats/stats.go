package stats

import (
	"encoding/json"
	"log"
	"logic/internal/auth"
	"net/http"

	"github.com/go-kivik/kivik/v4"
)

type Handler struct {
	Db        *kivik.DB
	Sessions  *kivik.DB
	Matchlogg *kivik.DB
	Auth      auth.Handler
}

func (h *Handler) UserStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Invalid request method", http.StatusMethodNotAllowed)
		return
	}

	playerID := r.URL.Query().Get("player_id")
	if playerID == "" {
		http.Error(w, "player_id is required", http.StatusBadRequest)
		return
	}

	// Get player document
	var player PlayerDocument

	err := h.Db.Get(r.Context(), playerID).ScanDoc(&player)
	if err != nil {
		http.Error(w, "Player not found", http.StatusNotFound)
		return
	}

	// Fetch all matches
	rows := h.Matchlogg.AllDocs(r.Context(), kivik.IncludeDocs())
	defer rows.Close()

	matchlog := []MatchLogg{}
	wins := 0

	for rows.Next() {
		var match struct {
			Game    string        `json:"game"`
			Status  string        `json:"status"`
			Players []MatchPlayer `json:"players"`
			Winner  string        `json:"winner"`
			Loser   string        `json:"loser"`
		}

		if err := rows.ScanDoc(&match); err != nil {
			log.Println("Failed to scan match:", err)
			continue
		}

		if match.Status != "finished" || match.Game != "tictactoe" {
			continue
		}

		// Check whether player participated
		involved := false

		for _, p := range match.Players {
			if p.Name == playerID {
				involved = true
				break
			}
		}

		if !involved {
			continue
		}

		matchlog = append(matchlog, MatchLogg{
			Players: match.Players,
			Winner:  match.Winner,
			Loser:   match.Loser,
		})

		if match.Winner == playerID {
			wins++
		}
	}

	if err := rows.Err(); err != nil {
		log.Println("Failed to retrieve matches:", err)
		http.Error(w, "Failed to retrieve matches", http.StatusInternalServerError)
		return
	}

	totalGames := len(matchlog)

	winrate := 0.0
	if totalGames > 0 {
		winrate = float64(wins) / float64(totalGames)
	}

	response := StatsResponse{
		Winrate:          winrate,
		EloTicTacToe:     player.UserElos.TicTacToe.Elo,
		TotalGamesPlayed: totalGames,
		Matchlog:         matchlog,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}
