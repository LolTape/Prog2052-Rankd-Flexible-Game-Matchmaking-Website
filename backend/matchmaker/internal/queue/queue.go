package queue

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"matchmaker/internal/matchmaking"
	"matchmaker/internal/model"
	"net/http"
	"sync"
	"time"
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

	var player struct {
		UserELOs struct {
			TicTacToe struct {
				ELO int `json:"elo"`
			} `json:"ticTacToe"`
		} `json:"userelos"`
	}

	row := h.DB.Get(r.Context(), req.PlayerID)
	if err := row.ScanDoc(&player); err != nil {
		log.Printf("Failed to find player %q: %v", req.PlayerID, err)
		http.Error(w, "Failed to find player", http.StatusNotFound)
		return
	}

	elo := player.UserELOs.TicTacToe.ELO

	added := addPlayerToQueue(req.PlayerID, elo, "ticTacToe")
	if !added {
		http.Error(w, "Player is already queued", http.StatusConflict)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)

	_ = json.NewEncoder(w).Encode(map[string]string{
		"status":    "queued",
		"player_id": req.PlayerID,
	})
}

func addPlayerToQueue(playerID string, elo int, game string) bool {
	queueMutex.Lock()
	defer queueMutex.Unlock()

	for _, entry := range playerQueue {
		if entry.PlayerID == playerID {
			return false
		}
	}

	playerQueue = append(playerQueue, model.QueueEntry{
		PlayerID: playerID,
		ELO:      elo,
		Game:     game,
		QueuedAt: time.Now(),
	})

	return true
}

func (h *Handler) GetQueue() []model.QueueEntry {
	queueMutex.Lock()
	defer queueMutex.Unlock()

	result := make([]model.QueueEntry, len(playerQueue))
	copy(result, playerQueue)

	return result
}

func (h *Handler) GetMatch(game string) []string {
	queueMutex.Lock()
	defer queueMutex.Unlock()

	n := len(playerQueue)
	if n < 2 {
		return nil
	}

	now := time.Now()

	for i := 0; i < n-1; i++ {
		if playerQueue[i].Game != game {
			continue
		}
		for j := i + 1; j < n; j++ {
			if playerQueue[j].Game != game {
				continue
			}
			differenceI := allowedDifference(playerQueue[i], now)
			differenceJ := allowedDifference(playerQueue[j], now)

			difference := differenceI
			if differenceJ > difference {
				difference = differenceJ
			}
			log.Printf(
				"Checking match between %q (ELO: %d) and %q (ELO: %d) with allowed difference %.2f",
				playerQueue[i].PlayerID, playerQueue[i].ELO,
				playerQueue[j].PlayerID, playerQueue[j].ELO,
				difference)
			if matchmaking.CheckMatch(
				playerQueue[i],
				playerQueue[j],
				difference,
			) {
				match := []string{
					playerQueue[i].PlayerID,
					playerQueue[j].PlayerID,
				}

				return match
			}
		}
	}

	return nil
}

func allowedDifference(entry model.QueueEntry, now time.Time) float64 {
	const (
		initialDifference = 0.1
		increment         = 0.1
		maxDifference     = 0.8
		secondsPerStep    = 20
	)

	waited := now.Sub(entry.QueuedAt)
	steps := int(waited.Seconds()) / secondsPerStep

	difference := initialDifference + float64(steps)*increment
	if difference > maxDifference {
		return maxDifference
	}

	return difference
}

// matchAndNotify finds a match and asks the WebSocket manager
// to create a session and notify both players.
func (h *Handler) matchAndNotify(game string) {
	if h.Notifier == nil {
		log.Println("No WebSocket match notifier configured")
		return
	}

	match := h.GetMatch(game)
	if len(match) != 2 {
		return
	}

	ok := h.Notifier.CreateMatchedSession(
		match[0],
		match[1],
		game,
	)

	if !ok {
		log.Printf(
			"Could not create session for players %q and %q",
			match[0],
			match[1],
		)
		return
	}

	log.Printf("Match created for players %s and %s", match[0], match[1])
}

func (h *Handler) RemoveFromQueue(w http.ResponseWriter, r *http.Request, playerID string) {
	// RemovePlayerFromQueue takes queueMutex itself
	removed := RemovePlayerFromQueue(playerID)
	if removed {
		_ = json.NewEncoder(w).Encode(map[string]string{
			"status":    "removed",
			"player_id": playerID,
		})
		return
	}
	log.Printf("Player %q not found in queue", playerID)
}

func (h *Handler) StartMatchmakingWorker() {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		games := getQueuedGames()

		for _, game := range games {
			h.matchAndNotify(game)
		}
	}
}

func getQueuedGames() []string {
	queueMutex.Lock()
	defer queueMutex.Unlock()

	games := make(map[string]struct{})

	for _, entry := range playerQueue {
		if entry.Game != "" {
			games[entry.Game] = struct{}{}
		}
	}

	result := make([]string, 0, len(games))

	for game := range games {
		result = append(result, game)
	}

	return result
}

func (h *Handler) JoinQueuePlayer(
	ctx context.Context,
	playerID string,
	game string,
) error {
	if playerID == "" {
		return errors.New("player_id is required")
	}

	var player struct {
		UserELOs map[string]struct {
			ELO int `json:"elo"`
		} `json:"userelos"`
	}

	row := h.DB.Get(ctx, playerID)
	if err := row.ScanDoc(&player); err != nil {
		return err
	}

	gameStats, exists := player.UserELOs[game]
	if !exists {
		return errors.New("player has no ELO for this game")
	}

	elo := gameStats.ELO

	if !addPlayerToQueue(playerID, elo, game) {
		return errors.New("player is already queued")
	}

	log.Printf("Player %q joined queue with ELO %d", playerID, elo)
	return nil
}

func RemovePlayerFromQueue(playerID string) bool {
	queueMutex.Lock()
	defer queueMutex.Unlock()

	for i, entry := range playerQueue {
		if entry.PlayerID == playerID {
			playerQueue = append(
				playerQueue[:i],
				playerQueue[i+1:]...,
			)
			return true
		}
	}

	return false
}

func findMatch(players []model.QueueEntry, game string) []string {
	if len(players) < 2 {
		return nil
	}

	now := time.Now()

	for i := 0; i < len(players)-1; i++ {
		if players[i].Game != game {
			continue
		}

		for j := i + 1; j < len(players); j++ {
			if players[j].Game != game {
				continue
			}

			differenceI := allowedDifference(players[i], now)
			differenceJ := allowedDifference(players[j], now)

			difference := differenceI
			if differenceJ > difference {
				difference = differenceJ
			}

			if matchmaking.CheckMatch(players[i], players[j], difference) {
				return []string{
					players[i].PlayerID,
					players[j].PlayerID,
				}
			}
		}
	}

	return nil
}
