package queue

import (
	"encoding/json"
	"log"
	"main/matchmaker/internal/matchmaking"
	"main/matchmaker/internal/model"
	"net/http"
	"sync"
)

var (
	playerQueue []model.QueueEntry
	queueMutex  sync.Mutex
)

func (h *Handler) JoinQueue(w http.ResponseWriter, r *http.Request) {
	var req JoinQueueRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	if req.PlayerID == "" {
		http.Error(w, "player_id is required", http.StatusBadRequest)
		return
	}

	// Read player ELO from CouchDB.
	var player struct {
		ELO int `json:"elo"`
	}

	row := h.DB.Get(r.Context(), req.PlayerID)
	if err := row.ScanDoc(&player); err != nil {
		log.Printf("Failed to find player %q: %v", req.PlayerID, err)
		http.Error(w, "Failed to find player", http.StatusNotFound)
		return
	}

	addPlayerToQueue(req.PlayerID, player.ELO)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)

	_ = json.NewEncoder(w).Encode(map[string]string{
		"status":    "queued",
		"player_id": req.PlayerID,
	})
}

func addPlayerToQueue(playerID string, elo int) {
	queueMutex.Lock()
	defer queueMutex.Unlock()

	playerQueue = append(playerQueue, model.QueueEntry{
		PlayerID: playerID,
		ELO:      elo,
	})
}

func (h *Handler) GetQueue() []model.QueueEntry {
	queueMutex.Lock()
	defer queueMutex.Unlock()

	result := make([]model.QueueEntry, len(playerQueue))
	copy(result, playerQueue)

	return result
}

func (h *Handler) GetMatch() []string {
	queueMutex.Lock()
	defer queueMutex.Unlock()

	n := len(playerQueue)
	if n < 2 {
		return nil
	}

	diffrence := 0.01 // Accaptable Winning Chance Difference
	increment := 0.01 // Increment for each iteration

	// Check each possible pair at most once.
	for {
		for i := 0; i < n-1; i++ {
			for j := i + 1; j < n; j++ {

				if matchmaking.CheckMatch(playerQueue[i], playerQueue[j], diffrence) {
					match := []string{
						playerQueue[i].PlayerID,
						playerQueue[j].PlayerID,
					}

					// Remove the matched players, preserving the order
					// of the remaining queue entries.
					playerQueue = append(playerQueue[:j], playerQueue[j+1:]...)
					playerQueue = append(playerQueue[:i], playerQueue[i+1:]...)

					return match
				}
			}
		}
		log.Println("No match found, increasing acceptable difference to:", diffrence)
		diffrence += increment
	}
}

func (h *Handler) RemoveFromQueue(w http.ResponseWriter, r *http.Request, playerID string) {
	queueMutex.Lock()
	defer queueMutex.Unlock()

	for i, entry := range playerQueue {
		if entry.PlayerID == playerID {
			playerQueue = append(playerQueue[:i], playerQueue[i+1:]...)

			_ = json.NewEncoder(w).Encode(map[string]string{
				"status":    "removed",
				"player_id": playerID,
			})

			return
		}
	}

	_ = json.NewEncoder(w).Encode(map[string]string{
		"status":    "not_found",
		"player_id": playerID,
	})
	log.Printf("Player %q not found in queue", playerID)
}
