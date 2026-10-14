package queue

import (
	"encoding/json"
	"net/http"
	"sync"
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

var (
	playerQueue []QueueEntry
	queueMutex  sync.Mutex
)

func addPlayerToQueue(playerID string, elo int) {
	queueMutex.Lock()
	defer queueMutex.Unlock()

	playerQueue = append(playerQueue, QueueEntry{
		PlayerID: playerID,
		ELO:      elo,
	})
}

func (h *Handler) GetQueue() []QueueEntry {
	queueMutex.Lock()
	defer queueMutex.Unlock()

	result := make([]QueueEntry, len(playerQueue))
	copy(result, playerQueue)

	return result
}
