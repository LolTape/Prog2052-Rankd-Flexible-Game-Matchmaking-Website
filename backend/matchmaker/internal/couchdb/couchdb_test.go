package couchdb

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	kivik "github.com/go-kivik/kivik/v4"
	_ "github.com/go-kivik/kivik/v4/couchdb"
)

func createTestDB(t *testing.T, handler http.HandlerFunc) *kivik.DB {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	client, err := kivik.New("couch", server.URL)
	if err != nil {
		t.Fatalf("failed to create CouchDB client: %v", err)
	}

	return client.DB("games")
}

func TestGetGameIDs(t *testing.T) {
	tests := []struct {
		name     string
		response string
		want     []string
	}{
		{
			name: "returns multiple game IDs",
			response: `{
				"total_rows": 2,
				"offset": 0,
				"rows": [
					{"id": "chess", "key": "chess", "value": {"rev": "1-a"}},
					{"id": "football", "key": "football", "value": {"rev": "1-b"}}
				]
			}`,
			want: []string{"chess", "football"},
		},
		{
			name: "returns one game ID",
			response: `{
				"total_rows": 1,
				"offset": 0,
				"rows": [
					{"id": "basketball", "key": "basketball", "value": {"rev": "1-a"}}
				]
			}`,
			want: []string{"basketball"},
		},
		{
			name: "returns empty slice when no games exist",
			response: `{
				"total_rows": 0,
				"offset": 0,
				"rows": []
			}`,
			want: []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := createTestDB(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/games/_all_docs" {
					http.NotFound(w, r)
					return
				}

				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, tt.response)
			})

			got, err := GetGameIDs(db)
			if err != nil {
				t.Fatalf("GetGameIDs() returned unexpected error: %v", err)
			}

			if len(got) != len(tt.want) {
				t.Errorf("GetGameIDs() = %v, want %v", got, tt.want)
				return
			}

			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Errorf("GetGameIDs() = %v, want %v", got, tt.want)
					return
				}
			}
		})
	}
}

func TestGetGameIDsServerError(t *testing.T) {
	db := createTestDB(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "CouchDB unavailable", http.StatusInternalServerError)
	})

	_, err := GetGameIDs(db)

	if err == nil {
		t.Fatal("expected an error when CouchDB returns HTTP 500")
	}
}

func TestGetServers(t *testing.T) {
	var requestedPath string

	db := createTestDB(t, func(w http.ResponseWriter, r *http.Request) {
		requestedPath = r.URL.Path

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("ETag", `"8-abc"`)
		fmt.Fprint(w, `{
			"_id": "servers",
			"_rev": "8-abc",
			"routers": ["192.168.0.115:8080"],
			"matchmaker": ["192.168.0.191:8080", "192.168.0.191:9090"],
			"matchmakertype": ["ticTacToe", "battleship"],
			"spillserver": ["192.168.0.10:8080", "192.168.0.10:9090"],
			"spillservertype": ["ticTacToe", "battleship"],
			"logikk": ["192.168.0.13:8080"]
		}`)
	})

	cfg, err := GetServers(context.Background(), db)
	if err != nil {
		t.Fatalf("GetServers() returned an error: %v", err)
	}

	// createTestDB opens the database "games"
	if requestedPath != "/games/servers" {
		t.Errorf("expected the document servers to be read, got path %q", requestedPath)
	}

	wantServers := []string{"192.168.0.10:8080", "192.168.0.10:9090"}
	if !reflect.DeepEqual(cfg.Spillserver, wantServers) {
		t.Errorf("Spillserver = %v, want %v", cfg.Spillserver, wantServers)
	}

	wantTypes := []string{"ticTacToe", "battleship"}
	if !reflect.DeepEqual(cfg.SpillserverType, wantTypes) {
		t.Errorf("SpillserverType = %v, want %v", cfg.SpillserverType, wantTypes)
	}
}

func TestGetServersError(t *testing.T) {
	db := createTestDB(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"error": "not_found", "reason": "missing"}`)
	})

	if _, err := GetServers(context.Background(), db); err == nil {
		t.Fatal("expected an error when config/servers does not exist")
	}
}

func TestGetGameIDsSkipsDesignDocuments(t *testing.T) {
	db := createTestDB(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{
			"total_rows": 3,
			"offset": 0,
			"rows": [
				{"id": "_design/views", "key": "_design/views", "value": {"rev": "1-a"}},
				{"id": "battleship", "key": "battleship", "value": {"rev": "1-b"}},
				{"id": "ticTacToe", "key": "ticTacToe", "value": {"rev": "1-c"}}
			]
		}`)
	})

	got, err := GetGameIDs(db)
	if err != nil {
		t.Fatalf("GetGameIDs() returned unexpected error: %v", err)
	}

	want := []string{"battleship", "ticTacToe"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("GetGameIDs() = %v, want %v", got, want)
	}
}

func TestGameExists(t *testing.T) {
	db := createTestDB(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case "/games/chess":
			w.Header().Set("ETag", `"1-abc"`)
			fmt.Fprint(w, `{"_id": "chess", "_rev": "1-abc", "name": "Chess", "module": "chess"}`)

		case "/games/broken":
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, `{"error": "internal_server_error", "reason": "broken"}`)

		default:
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"error": "not_found", "reason": "missing"}`)
		}
	})

	exists, err := GameExists(context.Background(), db, "chess")
	if err != nil || !exists {
		t.Errorf("GameExists(chess) = %v, %v, want true and no error", exists, err)
	}

	exists, err = GameExists(context.Background(), db, "checkers")
	if err != nil || exists {
		t.Errorf("GameExists(checkers) = %v, %v, want false and no error", exists, err)
	}

	// A database error is not the same as "the game does not exist"
	exists, err = GameExists(context.Background(), db, "broken")
	if err == nil || exists {
		t.Errorf("GameExists(broken) = %v, %v, want false and an error", exists, err)
	}
}
