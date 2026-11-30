package queue

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"matchmaker/internal/consts"
	"matchmaker/internal/matchmaking"
	"matchmaker/internal/model"
	"net/http"
	"sync"
	"time"
)

var (
	playerQueue []model.QueueEntry
	queueMutex  sync.Mutex

	// The games that have a matching round running right now
	roundsRunning = map[string]bool{}
	roundsMutex   sync.Mutex
)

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

// GetMatches returns every pair in the queue of a game that can be matched right now. A player is in at most one pair.
func (h *Handler) GetMatches(game string) [][2]string {
	queueMutex.Lock()
	defer queueMutex.Unlock()

	return findMatches(playerQueue, game, time.Now())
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

// How many sessions in a row may fail before a round gives up. When none can be created the game server is most likely
// the problem, and every attempt waits for its timeout.
const maxFailedInARow = 3

// matchAndNotify finds every match in the queue of a game, and asks the
// WebSocket manager to create a session for each and notify the players.
func (h *Handler) matchAndNotify(game string) {
	if h.Notifier == nil {
		log.Println("No WebSocket match notifier configured")
		return
	}

	// One round per game at a time. If the last round of this game is still
	// working, this one is skipped and the next tick tries again.
	if !startRound(game) {
		return
	}
	defer endRound(game)

	failedInARow := 0

	for _, match := range h.GetMatches(game) {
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

			// The two stay in the queue for the next round. The other pairs
			// are still tried, so one pair cannot hold up everyone else.
			failedInARow++
			if failedInARow == maxFailedInARow {
				log.Printf(
					"Stopped matching %q for this round: %d sessions in a row could not be created",
					game,
					failedInARow,
				)
				return
			}
			continue
		}

		failedInARow = 0
		log.Printf("Match created for players %s and %s", match[0], match[1])
	}
}

// startRound marks a game as being matched. It returns false when a round
// for the game is running already.
func startRound(game string) bool {
	roundsMutex.Lock()
	defer roundsMutex.Unlock()

	if roundsRunning[game] {
		return false
	}

	roundsRunning[game] = true
	return true
}

func endRound(game string) {
	roundsMutex.Lock()
	defer roundsMutex.Unlock()

	delete(roundsRunning, game)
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

		// Every game on its own goroutine, so a game with a slow game server does not hold up potential others.
		for _, game := range games {
			go h.matchAndNotify(game)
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
			ELO *int `json:"elo"`
		} `json:"userelos"`
	}

	row := h.DB.Get(ctx, playerID)
	if err := row.ScanDoc(&player); err != nil {
		return err
	}

	elo := RatingOrStart(player.UserELOs[game].ELO)

	if !addPlayerToQueue(playerID, elo, game) {
		return errors.New("player is already queued")
	}

	log.Printf("Player %q joined queue with ELO %d", playerID, elo)
	return nil
}

// A player without a rating for the game queues with StartingElo.
func RatingOrStart(stored *int) int {
	if stored == nil {
		return consts.StartingElo
	}
	return *stored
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

// findMatches pairs up the players of a game in the order they joined the queue: every player gets the first one after
// them who is close enough in rating and not paired yet.
func findMatches(players []model.QueueEntry, game string, now time.Time) [][2]string {
	var matches [][2]string
	paired := make([]bool, len(players))

	for i := range players {
		if paired[i] || players[i].Game != game {
			continue
		}

		for j := i + 1; j < len(players); j++ {
			if paired[j] || players[j].Game != game {
				continue
			}

			// The one who has waited the longest decides how far apart they can be
			difference := max(
				allowedDifference(players[i], now),
				allowedDifference(players[j], now),
			)

			if matchmaking.CheckMatch(players[i], players[j], difference) {
				matches = append(matches, [2]string{
					players[i].PlayerID,
					players[j].PlayerID,
				})
				paired[i], paired[j] = true, true
				break
			}
		}
	}

	return matches
}

// findMatch returns the first match in the queue of a game, or nil.
func findMatch(players []model.QueueEntry, game string) []string {
	matches := findMatches(players, game, time.Now())
	if len(matches) == 0 {
		return nil
	}

	return matches[0][:]
}
