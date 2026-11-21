package couchdb

import (
	"fmt"
	"net/http"
	"net/http/httptest"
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
