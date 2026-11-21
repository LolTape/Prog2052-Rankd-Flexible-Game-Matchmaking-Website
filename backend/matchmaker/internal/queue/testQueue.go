package queue

import (
	"sync"
	"time"

	"matchmaker/internal/model"
)

type QueueStore struct {
	mu      sync.Mutex
	players []model.QueueEntry
}

func NewQueueStore() *QueueStore {
	return &QueueStore{
		players: make([]model.QueueEntry, 0),
	}
}

func (q *QueueStore) Add(playerID string, elo int, game string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()

	for _, entry := range q.players {
		if entry.PlayerID == playerID {
			return false
		}
	}

	q.players = append(q.players, model.QueueEntry{
		PlayerID: playerID,
		ELO:      elo,
		Game:     game,
		QueuedAt: time.Now(),
	})

	return true
}

func (q *QueueStore) Get() []model.QueueEntry {
	q.mu.Lock()
	defer q.mu.Unlock()

	result := make([]model.QueueEntry, len(q.players))
	copy(result, q.players)

	return result
}

func (q *QueueStore) Remove(playerID string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()

	for i, entry := range q.players {
		if entry.PlayerID == playerID {
			q.players = append(q.players[:i], q.players[i+1:]...)
			return true
		}
	}

	return false
}
