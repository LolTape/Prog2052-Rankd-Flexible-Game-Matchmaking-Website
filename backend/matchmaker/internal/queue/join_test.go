package queue

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"matchmaker/internal/consts"

	kivik "github.com/go-kivik/kivik/v4"
	_ "github.com/go-kivik/kivik/v4/couchdb"
)

// fakeUserDB is a read-only stand-in CouchDB with user documents.
type fakeUserDB struct {
	mu     sync.Mutex
	users  map[string]map[string]interface{}
	writes []string
}

func (f *fakeUserDB) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")

	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		f.writes = append(f.writes, r.Method+" "+r.URL.Path)
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"forbidden","reason":"this test database is read-only"}`))
		return
	}

	user, ok := f.users[strings.TrimPrefix(r.URL.Path, "/users/")]
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"not_found","reason":"missing"}`))
		return
	}

	w.Header().Set("ETag", `"1-abc"`)
	_ = json.NewEncoder(w).Encode(user)
}

func newUserDatabase(t *testing.T, users map[string]map[string]interface{}) (*kivik.DB, *fakeUserDB) {
	t.Helper()

	for id, user := range users {
		user["_id"] = id
		user["_rev"] = "1-abc"
	}

	fake := &fakeUserDB{users: users}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)

	client, err := kivik.New("couch", server.URL)
	if err != nil {
		t.Fatalf("failed to create CouchDB client: %v", err)
	}

	return client.DB("users"), fake
}

func queuedELO(h *Handler, playerID string) (int, string, bool) {
	for _, entry := range h.GetQueue() {
		if entry.PlayerID == playerID {
			return entry.ELO, entry.Game, true
		}
	}
	return 0, "", false
}

func TestRatingOrStart(t *testing.T) {
	if got := RatingOrStart(nil); got != consts.StartingElo {
		t.Errorf("RatingOrStart(nil) = %d, want %d", got, consts.StartingElo)
	}

	for _, stored := range []int{0, 480, 1500} {
		if got := RatingOrStart(&stored); got != stored {
			t.Errorf("RatingOrStart(%d) = %d, a stored rating must be used as it is", stored, got)
		}
	}
}

func TestJoinQueuePlayerUsesTheRatingForTheGame(t *testing.T) {
	tests := []struct {
		name string
		user map[string]interface{}
		game string
		want int
	}{
		{
			name: "rating for the game",
			user: map[string]interface{}{"userelos": map[string]interface{}{
				"ticTacToe":  map[string]interface{}{"elo": 1200, "gamesPlayed": 30},
				"battleship": map[string]interface{}{"elo": 700, "gamesPlayed": 3},
			}},
			game: "battleship",
			want: 700,
		},
		{
			name: "game added after the player registered",
			user: map[string]interface{}{"userelos": map[string]interface{}{
				"ticTacToe": map[string]interface{}{"elo": 1200, "gamesPlayed": 30},
			}},
			game: "chess",
			want: consts.StartingElo,
		},
		{
			name: "player without any ratings",
			user: map[string]interface{}{"userelos": map[string]interface{}{}},
			game: "ticTacToe",
			want: consts.StartingElo,
		},
		{
			name: "player without the userelos field",
			user: map[string]interface{}{},
			game: "ticTacToe",
			want: consts.StartingElo,
		},
		{
			name: "a stored rating of 0 is used as it is",
			user: map[string]interface{}{"userelos": map[string]interface{}{
				"ticTacToe": map[string]interface{}{"elo": 0, "gamesPlayed": 12},
			}},
			game: "ticTacToe",
			want: 0,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			resetTestQueue()
			t.Cleanup(resetTestQueue)

			test.user["username"] = "alice"
			users, fake := newUserDatabase(t, map[string]map[string]interface{}{"alice": test.user})

			h := &Handler{DB: users}
			if err := h.JoinQueuePlayer(context.Background(), "alice", test.game); err != nil {
				t.Fatalf("JoinQueuePlayer returned an error: %v", err)
			}

			elo, game, queued := queuedELO(h, "alice")
			if !queued {
				t.Fatal("alice is not in the queue")
			}
			if elo != test.want || game != test.game {
				t.Errorf("queued with ELO %d for %q, want %d for %q", elo, game, test.want, test.game)
			}

			// Joining a queue must not save anything in the user document
			if len(fake.writes) != 0 {
				t.Errorf("joining the queue wrote to the user database: %v", fake.writes)
			}
		})
	}
}

func TestJoinQueuePlayerRejectsUnknownAndQueuedPlayers(t *testing.T) {
	resetTestQueue()
	t.Cleanup(resetTestQueue)

	users, _ := newUserDatabase(t, map[string]map[string]interface{}{
		"alice": {"username": "alice"},
	})
	h := &Handler{DB: users}

	if err := h.JoinQueuePlayer(context.Background(), "", "ticTacToe"); err == nil {
		t.Error("expected an error without a player id")
	}
	if err := h.JoinQueuePlayer(context.Background(), "nobody", "ticTacToe"); err == nil {
		t.Error("expected an error for a player that does not exist")
	}
	if len(h.GetQueue()) != 0 {
		t.Errorf("nobody should be queued yet, queue is %v", h.GetQueue())
	}

	if err := h.JoinQueuePlayer(context.Background(), "alice", "ticTacToe"); err != nil {
		t.Fatalf("JoinQueuePlayer returned an error: %v", err)
	}
	if err := h.JoinQueuePlayer(context.Background(), "alice", "ticTacToe"); err == nil {
		t.Error("expected an error when the player is already queued")
	}
}
