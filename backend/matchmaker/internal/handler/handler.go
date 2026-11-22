package handler

import (
	"context"
	"encoding/json"
	"matchmaker/internal/consts"
	"matchmaker/internal/queue"
	"net/http"
)

func HandleRequests(
	w http.ResponseWriter,
	r *http.Request,
	queueHandler *queue.Handler,
) {
	switch r.Method {
	case http.MethodGet:
		switch r.URL.Path {
		case consts.DEFAULT_PATH:
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("Matchmaking server is running!"))

		case consts.GET_QUEUE_PATH:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(queueHandler.GetQueue())

		default:
			http.NotFound(w, r)
		}

	case http.MethodPost:
		http.NotFound(w, r)

	case http.MethodDelete:
		switch r.URL.Path {
		case consts.REMOVE_FROM_QUEUE_PATH:
			playerID := r.URL.Query().Get("player_id")
			if playerID == "" {
				http.Error(
					w,
					"Missing player_id parameter",
					http.StatusBadRequest,
				)
				return
			}

			queueHandler.RemoveFromQueue(w, r, playerID)

		default:
			http.NotFound(w, r)
		}

	default:
		w.Header().Set("Allow", "GET, POST, DELETE")
		http.Error(
			w,
			"Method not allowed",
			http.StatusMethodNotAllowed,
		)
	}
}

type GameChecker interface {
	Has(ctx context.Context, game string) bool
}

// GameQueue handles /queue/<game>. A game goes to serveGame, everything
// else (/queue/get, /queue/remove, unknown games) goes to other.
func GameQueue(
	games GameChecker,
	serveGame func(w http.ResponseWriter, r *http.Request, game string),
	other http.HandlerFunc,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		game := r.PathValue("game")

		switch r.URL.Path {
		case consts.GET_QUEUE_PATH, consts.REMOVE_FROM_QUEUE_PATH:
			other(w, r)
			return
		}

		if !games.Has(r.Context(), game) {
			other(w, r)
			return
		}

		serveGame(w, r, game)
	}
}
