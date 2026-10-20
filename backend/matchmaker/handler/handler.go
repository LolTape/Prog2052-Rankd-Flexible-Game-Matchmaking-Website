package handler

import (
	"encoding/json"
	"main/matchmaker/internal/consts"
	"main/matchmaker/internal/queue"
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

		case consts.GET_MATCH_PATH:
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(queueHandler.GetMatch())

		default:
			http.NotFound(w, r)
		}

	case http.MethodPost:
		switch r.URL.Path {
		case consts.JOIN_QUEUE_PATH:
			queueHandler.JoinQueue(w, r)

		default:
			http.NotFound(w, r)
		}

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
