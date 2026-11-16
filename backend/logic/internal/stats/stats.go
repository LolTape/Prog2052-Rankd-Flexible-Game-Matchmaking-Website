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
	matchlog := []MatchLogg{}
	wins := 0
	rows := h.Matchlogg.AllDocs(r.Context(), kivik.IncludeDocs())
	defer rows.Close()

	for rows.Next() {
		var match struct {
			Game    string   `json:"game"`
			Status  string   `json:"status"`
			Players []string `json:"players"`
			Winner  string   `json:"winner"`
		}

		if err := rows.ScanDoc(&match); err != nil {
			log.Println("Failed to scan match:", err)
			continue
		}

		if match.Status != "finished" {
			continue
		}

		if len(match.Players) != 2 {
			continue
		}

		// Check whether this player participated
		involved := false
		for _, p := range match.Players {
			if p == playerID {
				involved = true
				break
			}
		}

		if !involved {
			continue
		}

		// Resolve winner and loser
		var winnerName string
		var loserName string

		switch match.Winner {
		case "player1":
			winnerName = match.Players[0]
			loserName = match.Players[1]
		case "player2":
			winnerName = match.Players[1]
			loserName = match.Players[0]
		default:
			continue
		}

		if winnerName == playerID {
			wins++
		}

		matchEntry := MatchLogg{
			Game: match.Game,
			Players: []MatchPlayer{
				{Name: match.Players[0]},
				{Name: match.Players[1]},
			},
			Winner: winnerName,
			Loser:  loserName,
		}

		matchlog = append(matchlog, matchEntry)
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

	eloList := make([]EloList, 0, len(player.UserElos))

	for game, stats := range player.UserElos {
		eloList = append(eloList, EloList{
			GameName:    game,
			Elo:         stats.Elo,
			GamesPlayed: stats.GamesPlayed,
		})
	}

	response := StatsResponse{
		Winrate:          winrate,
		Elo:              eloList,
		TotalGamesPlayed: totalGames,
		Matchlog:         matchlog,
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		log.Println("Failed to encode stats response:", err)
	}
}
