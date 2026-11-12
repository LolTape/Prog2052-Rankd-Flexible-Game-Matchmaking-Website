package games

import (
	"encoding/json"
	"log"
	"net/http"
	"sort"
	"strings"

	"github.com/go-kivik/kivik/v4"
)

// Game is one document in the games database. The document _id is the game
// id used everywhere else (queue path, Elo, match results), e.g. "ticTacToe".
type Game struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// Module is the file name (without extension) of the game's frontend
	// code: js/game/<module>.js and css/<module>.css. Empty means the game
	// is listed but cannot be played yet.
	Module string `json:"module,omitempty"`
	// TurnSeconds is how long a player has to make a move. 0 means no timer.
	TurnSeconds int `json:"turnSeconds,omitempty"`
	// Order decides the position in the game selector, lowest first.
	Order int `json:"order"`
}

// gameDoc is how a game is stored in CouchDB.
type gameDoc struct {
	ID          string `json:"_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Module      string `json:"module"`
	TurnSeconds int    `json:"turnSeconds"`
	Order       int    `json:"order"`
}

type Handler struct {
	Db *kivik.DB
}

// GamesHandler returns every game in the games database as a JSON list.
func (h *Handler) GamesHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	rows := h.Db.AllDocs(r.Context(), kivik.IncludeDocs())
	defer rows.Close()

	games := []Game{}
	for rows.Next() {
		var doc gameDoc
		if err := rows.ScanDoc(&doc); err != nil {
			log.Printf("Unable to read game document: %v", err)
			http.Error(w, "Could not load games", http.StatusInternalServerError)
			return
		}

		// Design documents live in the same database but are not games
		if strings.HasPrefix(doc.ID, "_design/") {
			continue
		}

		name := doc.Name
		if name == "" {
			name = doc.ID
		}

		games = append(games, Game{
			ID:          doc.ID,
			Name:        name,
			Description: doc.Description,
			Module:      doc.Module,
			TurnSeconds: doc.TurnSeconds,
			Order:       doc.Order,
		})
	}
	if err := rows.Err(); err != nil {
		log.Printf("Unable to list games: %v", err)
		http.Error(w, "Could not load games", http.StatusInternalServerError)
		return
	}

	sort.SliceStable(games, func(i, j int) bool {
		if games[i].Order != games[j].Order {
			return games[i].Order < games[j].Order
		}
		return games[i].Name < games[j].Name
	})

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(games); err != nil {
		log.Printf("Unable to encode games: %v", err)
	}
}
