package handler

import (
	"context"
	"matchmaker/internal/consts"
	"matchmaker/internal/games"
	"matchmaker/internal/queue"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

type gamesDatabase map[string]bool

func (g gamesDatabase) lookup(_ context.Context, game string) (bool, error) {
	return g[game], nil
}

// newTestRouter builds the routes the same way as server.MainFunction.
func newTestRouter(registry *games.Registry, served *[]string) *http.ServeMux {
	queueHandler := &queue.Handler{}
	router := http.NewServeMux()

	router.HandleFunc(consts.DEFAULT_PATH, func(w http.ResponseWriter, r *http.Request) {
		HandleRequests(w, r, queueHandler)
	})

	router.HandleFunc(consts.GAME_QUEUE_PATH, GameQueue(
		registry,
		func(w http.ResponseWriter, r *http.Request, game string) {
			*served = append(*served, game)
			w.WriteHeader(http.StatusSwitchingProtocols)
		},
		func(w http.ResponseWriter, r *http.Request) {
			HandleRequests(w, r, queueHandler)
		},
	))

	return router
}

func request(router http.Handler, method, path string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(method, path, nil))
	return recorder
}

func TestGameQueueServesGamesKnownFromTheStart(t *testing.T) {
	registry := games.NewRegistry(gamesDatabase{}.lookup)
	registry.Add("ticTacToe", "battleship")

	var served []string
	router := newTestRouter(registry, &served)

	for _, game := range []string{"ticTacToe", "battleship"} {
		if got := request(router, http.MethodGet, "/queue/"+game+"?player_id=alice"); got.Code != http.StatusSwitchingProtocols {
			t.Errorf("/queue/%s: status = %d, want %d", game, got.Code, http.StatusSwitchingProtocols)
		}
	}
	if !reflect.DeepEqual(served, []string{"ticTacToe", "battleship"}) {
		t.Errorf("served = %v", served)
	}
}

func TestGameQueueFindsANewGameInTheDatabase(t *testing.T) {
	database := gamesDatabase{}
	registry := games.NewRegistry(database.lookup)
	registry.Add("ticTacToe")

	var served []string
	router := newTestRouter(registry, &served)

	// Not in the database yet
	if got := request(router, http.MethodGet, "/queue/chess?player_id=alice"); got.Code != http.StatusNotFound {
		t.Fatalf("before the game exists: status = %d, want %d", got.Code, http.StatusNotFound)
	}
	if len(served) != 0 {
		t.Fatalf("a queue was opened for a game that does not exist: %v", served)
	}

	// The game is added to the database
	database["chess"] = true

	if got := request(router, http.MethodGet, "/queue/chess?player_id=alice"); got.Code != http.StatusSwitchingProtocols {
		t.Fatalf("after the game was added: status = %d, want %d", got.Code, http.StatusSwitchingProtocols)
	}
	if !reflect.DeepEqual(served, []string{"chess"}) {
		t.Errorf("served = %v, want [chess]", served)
	}
	if !reflect.DeepEqual(registry.Known(), []string{"chess", "ticTacToe"}) {
		t.Errorf("known games = %v, want chess and ticTacToe", registry.Known())
	}
}

func TestGameQueueKeepsTheOtherQueueRoutes(t *testing.T) {
	registry := games.NewRegistry(gamesDatabase{"get": true, "remove": true}.lookup)
	registry.Add("get", "remove")

	var served []string
	router := newTestRouter(registry, &served)

	got := request(router, http.MethodGet, consts.GET_QUEUE_PATH)
	if got.Code != http.StatusOK || got.Header().Get("Content-Type") != "application/json" {
		t.Errorf("GET %s: status = %d, Content-Type = %q, want the queue as JSON",
			consts.GET_QUEUE_PATH, got.Code, got.Header().Get("Content-Type"))
	}

	got = request(router, http.MethodDelete, consts.REMOVE_FROM_QUEUE_PATH)
	if got.Code != http.StatusBadRequest {
		t.Errorf("DELETE %s without player_id: status = %d, want %d",
			consts.REMOVE_FROM_QUEUE_PATH, got.Code, http.StatusBadRequest)
	}

	if len(served) != 0 {
		t.Errorf("/queue/get and /queue/remove were treated as games: %v", served)
	}
}

func TestGameQueueLeavesTheRestOfTheRoutesAlone(t *testing.T) {
	registry := games.NewRegistry(gamesDatabase{}.lookup)
	registry.Add("ticTacToe")

	var served []string
	router := newTestRouter(registry, &served)

	tests := []struct {
		name   string
		method string
		path   string
		want   int
	}{
		{name: "health check", method: http.MethodGet, path: "/", want: http.StatusOK},
		{name: "unknown route", method: http.MethodGet, path: "/unknown", want: http.StatusNotFound},
		{name: "unknown game", method: http.MethodGet, path: "/queue/checkers", want: http.StatusNotFound},
		{name: "design document is not a game", method: http.MethodGet, path: "/queue/_design", want: http.StatusNotFound},
		{name: "path below a game", method: http.MethodGet, path: "/queue/ticTacToe/extra", want: http.StatusNotFound},
		{name: "old join route", method: http.MethodPost, path: "/queue/join", want: http.StatusNotFound},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := request(router, test.method, test.path); got.Code != test.want {
				t.Errorf("%s %s: status = %d, want %d", test.method, test.path, got.Code, test.want)
			}
		})
	}

	if len(served) != 0 {
		t.Errorf("a queue was opened by a request that is not for a game: %v", served)
	}
}
