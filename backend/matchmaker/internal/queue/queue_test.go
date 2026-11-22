package queue

import (
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"matchmaker/internal/model"
)

func TestAllowedDifference(t *testing.T) {
	tests := []struct {
		name     string
		wait     time.Duration
		expected float64
	}{
		{
			name:     "new player",
			wait:     0,
			expected: 0.1,
		},
		{
			name:     "20 seconds",
			wait:     20 * time.Second,
			expected: 0.2,
		},
		{
			name:     "40 seconds",
			wait:     40 * time.Second,
			expected: 0.3,
		},
		{
			name:     "maximum reached",
			wait:     200 * time.Second,
			expected: 0.8,
		},
		{
			name:     "maximum exceeded",
			wait:     500 * time.Second,
			expected: 0.8,
		},
	}

	now := time.Now()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			entry := model.QueueEntry{
				QueuedAt: now.Add(-tt.wait),
			}

			got := allowedDifference(entry, now)

			if math.Abs(got-tt.expected) > 0.000001 {
				t.Errorf(
					"expected %.2f, got %.2f",
					tt.expected,
					got,
				)
			}
		})
	}
}

func TestGetMatch(t *testing.T) {
	tests := []struct {
		name      string
		players   []model.QueueEntry
		game      string
		wantMatch bool
	}{
		{
			name: "two players same game",
			players: []model.QueueEntry{
				{PlayerID: "p1", ELO: 1000, Game: "ticTacToe"},
				{PlayerID: "p2", ELO: 1050, Game: "ticTacToe"},
			},
			game:      "ticTacToe",
			wantMatch: true,
		},
		{
			name: "players different games",
			players: []model.QueueEntry{
				{PlayerID: "p1", ELO: 1000, Game: "ticTacToe"},
				{PlayerID: "p2", ELO: 1000, Game: "chess"},
			},
			game:      "ticTacToe",
			wantMatch: false,
		},
		{
			name: "only one player",
			players: []model.QueueEntry{
				{PlayerID: "p1", ELO: 1000, Game: "ticTacToe"},
			},
			game:      "ticTacToe",
			wantMatch: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := NewQueueStore()

			for _, p := range tt.players {
				q.Add(p.PlayerID, p.ELO, p.Game)
			}

			// Test matchmaking using the isolated queue.
			match := findMatch(q.Get(), tt.game)

			if (len(match) == 2) != tt.wantMatch {
				t.Errorf(
					"expected match=%v, got %v",
					tt.wantMatch,
					match,
				)
			}
		})
	}
}

func resetTestQueue() {
	queueMutex.Lock()
	defer queueMutex.Unlock()
	playerQueue = nil
}

func TestAddPlayerToQueue(t *testing.T) {
	resetTestQueue()
	t.Cleanup(resetTestQueue)

	tests := []struct {
		name     string
		playerID string
		elo      int
		game     string
		want     bool
	}{
		{
			name:     "add new player",
			playerID: "player1",
			elo:      1000,
			game:     "chess",
			want:     true,
		},
		{
			name:     "reject duplicate player",
			playerID: "player1",
			elo:      1200,
			game:     "ticTacToe",
			want:     false,
		},
		{
			name:     "add another player",
			playerID: "player2",
			elo:      1100,
			game:     "chess",
			want:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := addPlayerToQueue(tt.playerID, tt.elo, tt.game)

			if got != tt.want {
				t.Errorf("addPlayerToQueue() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRemovePlayerFromQueue(t *testing.T) {
	resetTestQueue()
	t.Cleanup(resetTestQueue)

	addPlayerToQueue("player1", 1000, "chess")
	addPlayerToQueue("player2", 1100, "chess")

	if !RemovePlayerFromQueue("player1") {
		t.Fatal("expected player1 to be removed")
	}

	if RemovePlayerFromQueue("player1") {
		t.Error("expected removing player1 again to return false")
	}

	if !RemovePlayerFromQueue("player2") {
		t.Error("expected player2 to be removed")
	}

	if RemovePlayerFromQueue("unknown") {
		t.Error("expected removing unknown player to return false")
	}

	if len(playerQueue) != 0 {
		t.Errorf("expected empty queue, got %d players", len(playerQueue))
	}
}

func TestGetQueuedGames(t *testing.T) {
	resetTestQueue()
	t.Cleanup(resetTestQueue)

	addPlayerToQueue("player1", 1000, "chess")
	addPlayerToQueue("player2", 1100, "chess")
	addPlayerToQueue("player3", 1200, "ticTacToe")
	addPlayerToQueue("player4", 1300, "")

	got := getQueuedGames()

	// Map iteration order is not guaranteed, so compare as sets.
	gotSet := make(map[string]bool)
	for _, game := range got {
		gotSet[game] = true
	}

	if len(gotSet) != 2 || !gotSet["chess"] || !gotSet["ticTacToe"] {
		t.Errorf("getQueuedGames() = %v, want chess and ticTacToe", got)
	}
}

func TestGetQueuedGamesEmpty(t *testing.T) {
	resetTestQueue()
	t.Cleanup(resetTestQueue)

	got := getQueuedGames()

	if len(got) != 0 {
		t.Errorf("expected no queued games, got %v", got)
	}
}

func TestAddPlayerToQueueStoresPlayerDetails(t *testing.T) {
	resetTestQueue()
	t.Cleanup(resetTestQueue)

	added := addPlayerToQueue("player1", 1500, "chess")
	if !added {
		t.Fatal("expected player to be added")
	}

	if len(playerQueue) != 1 {
		t.Fatalf("expected 1 player, got %d", len(playerQueue))
	}

	got := playerQueue[0]

	if got.PlayerID != "player1" {
		t.Errorf("PlayerID = %q, want player1", got.PlayerID)
	}

	if got.ELO != 1500 {
		t.Errorf("ELO = %d, want 1500", got.ELO)
	}

	if got.Game != "chess" {
		t.Errorf("Game = %q, want chess", got.Game)
	}

	if got.QueuedAt.IsZero() {
		t.Error("expected QueuedAt to be set")
	}
}

// Keep this compile-time reference if QueueEntry is used elsewhere
// in this test file.
var _ model.QueueEntry

// DELETE /queue/remove used to take queueMutex twice and hang.
func TestRemoveFromQueueHandlerDoesNotLockTheQueue(t *testing.T) {
	resetTestQueue()
	t.Cleanup(resetTestQueue)

	if !addPlayerToQueue("player1", 500, "ticTacToe") {
		t.Fatal("could not queue player1")
	}

	h := &Handler{}
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/queue/remove?player_id=player1", nil)

	done := make(chan struct{})
	go func() {
		h.RemoveFromQueue(recorder, req, "player1")
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("RemoveFromQueue did not return: it is waiting for a lock it already holds")
	}

	if len(h.GetQueue()) != 0 {
		t.Errorf("player1 should be removed from the queue, queue is %v", h.GetQueue())
	}

	// The queue is still usable afterwards
	if !addPlayerToQueue("player2", 500, "ticTacToe") {
		t.Error("the queue should accept a new player after a removal")
	}
}
