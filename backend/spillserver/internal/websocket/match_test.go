package websocket

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"spillserver/internal/elo"

	"github.com/go-kivik/kivik/v4/driver"
	"github.com/go-kivik/kivik/v4/mockdb"
)

// TestCreateMatchPersistsDocumentAndCreatesSession verifies the API response and both forms of match state.
func TestCreateMatchPersistsDocumentAndCreatesSession(t *testing.T) {
	// The address in the request is saved, not the one in the environment
	t.Setenv("SPILLSERVER_IP", "10.9.9.9")
	matches := newMemoryDatabase(t, "matches")
	manager := NewManager(nil, matches)

	request := httptest.NewRequest(http.MethodPost, "/match", strings.NewReader(
		`{"id":" match-1 ","game":" tictactoe ","players":[" alice ","bob"],"server":" 127.0.0.1:9090 "}`,
	))
	response := httptest.NewRecorder()
	manager.CreateMatch(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusCreated, response.Body)
	}
	if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", got)
	}

	var result map[string]string
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatalf("could not decode response: %v", err)
	}
	if result["sessionId"] != "match-1" || result["status"] != "created" {
		t.Errorf("response = %#v, want created match-1", result)
	}

	var document MatchDocument
	if err := matches.Get(context.Background(), "match-1").ScanDoc(&document); err != nil {
		t.Fatalf("could not read persisted match: %v", err)
	}
	if document.ID != "match-1" || document.Game != "tictactoe" ||
		document.Status != "active" || document.Server != "127.0.0.1:9090" ||
		len(document.Players) != 2 || document.Players[0] != "alice" || document.Players[1] != "bob" {
		t.Errorf("persisted match = %+v, has unexpected fields", document)
	}

	session := manager.session["match-1"]
	if session == nil || session.PlayerIDs != [2]string{"alice", "bob"} || session.Game != "tictactoe" {
		t.Errorf("in-memory session = %+v, want match-1 with players alice and bob", session)
	}
}

// TestCreateMatchFallsBackToOwnAddressWithPort covers a request without an address.
func TestCreateMatchFallsBackToOwnAddressWithPort(t *testing.T) {
	t.Setenv("SPILLSERVER_IP", "127.0.0.1")
	t.Setenv("PORT", "9090")
	matches := newMemoryDatabase(t, "matches")
	manager := NewManager(nil, matches)

	response := httptest.NewRecorder()
	manager.CreateMatch(response, httptest.NewRequest(http.MethodPost, "/match", strings.NewReader(
		`{"id":"match-1","game":"tictactoe","players":["alice","bob"]}`,
	)))
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusCreated, response.Body)
	}

	var document MatchDocument
	if err := matches.Get(context.Background(), "match-1").ScanDoc(&document); err != nil {
		t.Fatalf("could not read persisted match: %v", err)
	}
	if document.Server != "127.0.0.1:9090" {
		t.Errorf("saved server = %q, want 127.0.0.1:9090", document.Server)
	}
}

// TestMatchServerAddress checks which address ends up in the match document.
func TestMatchServerAddress(t *testing.T) {
	tests := []struct {
		name      string
		requested string
		envIP     string
		envPort   string
		want      string
	}{
		{name: "address from the matchmaker is used as it is", requested: "192.168.0.10:9090", envIP: "10.9.9.9", envPort: "8080", want: "192.168.0.10:9090"},
		{name: "spaces around the address are removed", requested: " 192.168.0.10:9090 ", want: "192.168.0.10:9090"},
		{name: "fallback adds the port the server listens on", envIP: "192.168.0.10", envPort: "9090", want: "192.168.0.10:9090"},
		{name: "fallback adds the default port when PORT is not set", envIP: "192.168.0.10", want: "192.168.0.10:8080"},
		{name: "fallback keeps a port that is already there", envIP: "192.168.0.10:7070", envPort: "9090", want: "192.168.0.10:7070"},
		{name: "fallback works with a host name", envIP: "spillserver", envPort: "9090", want: "spillserver:9090"},
		{name: "nothing to go on gives an empty address", want: ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("SPILLSERVER_IP", test.envIP)
			t.Setenv("PORT", test.envPort)
			if got := matchServerAddress(test.requested); got != test.want {
				t.Errorf("matchServerAddress(%q) = %q, want %q", test.requested, got, test.want)
			}
		})
	}
}

// TestCreateMatchRejectsInvalidRequests checks input shape and HTTP method validation.
func TestCreateMatchRejectsInvalidRequests(t *testing.T) {
	matches := newMemoryDatabase(t, "matches")
	tests := []struct {
		name   string
		method string
		body   string
		want   int
	}{
		{name: "unsupported method", method: http.MethodGet, body: `{}`, want: http.StatusMethodNotAllowed},
		{name: "invalid JSON", method: http.MethodPost, body: `{`, want: http.StatusBadRequest},
		{name: "same player twice", method: http.MethodPost, body: `{"id":"m1","game":"tictactoe","players":["alice","alice"]}`, want: http.StatusBadRequest},
		{name: "wrong player count", method: http.MethodPost, body: `{"id":"m1","game":"tictactoe","players":["alice"]}`, want: http.StatusBadRequest},
		{name: "blank field", method: http.MethodPost, body: `{"id":" ","game":"tictactoe","players":["alice","bob"]}`, want: http.StatusBadRequest},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			manager := NewManager(nil, matches)
			response := httptest.NewRecorder()
			manager.CreateMatch(response, httptest.NewRequest(test.method, "/match", strings.NewReader(test.body)))
			if response.Code != test.want {
				t.Errorf("status = %d, want %d", response.Code, test.want)
			}
		})
	}
}

// TestCreateMatchRejectsDuplicateMatchAndPlayers prevents overlapping active sessions.
func TestCreateMatchRejectsDuplicateMatchAndPlayers(t *testing.T) {
	tests := []struct {
		name      string
		requestID string
		session   *Session
	}{
		{
			name:      "duplicate match ID",
			requestID: "existing",
			session:   &Session{ID: "existing", PlayerIDs: [2]string{"alice", "carol"}},
		},
		{
			name:      "player already matched",
			requestID: "new-match",
			session:   &Session{ID: "existing", PlayerIDs: [2]string{"alice", "carol"}},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("SPILLSERVER_IP", "127.0.0.1")
			manager := NewManager(nil, newMemoryDatabase(t, "matches"))
			manager.session[test.session.ID] = test.session
			body := `{"id":"` + test.requestID + `","game":"tictactoe","players":["alice","bob"]}`
			response := httptest.NewRecorder()
			manager.CreateMatch(response, httptest.NewRequest(http.MethodPost, "/match", strings.NewReader(body)))
			if response.Code != http.StatusConflict {
				t.Errorf("status = %d, want %d", response.Code, http.StatusConflict)
			}
		})
	}
}

// TestCreateMatchRequiresDatabaseAndServerAddress checks setup and persistence failures.
func TestCreateMatchRequiresDatabaseAndServerAddress(t *testing.T) {
	body := `{"id":"m1","game":"tictactoe","players":["alice","bob"]}`

	t.Run("database is not configured", func(t *testing.T) {
		manager := NewManager(nil, nil)
		response := httptest.NewRecorder()
		manager.CreateMatch(response, httptest.NewRequest(http.MethodPost, "/match", strings.NewReader(body)))
		if response.Code != http.StatusInternalServerError {
			t.Errorf("status = %d, want %d", response.Code, http.StatusInternalServerError)
		}
	})

	t.Run("server address is not configured", func(t *testing.T) {
		t.Setenv("SPILLSERVER_IP", "")
		manager := NewManager(nil, newMemoryDatabase(t, "matches"))
		response := httptest.NewRecorder()
		manager.CreateMatch(response, httptest.NewRequest(http.MethodPost, "/match", strings.NewReader(body)))
		if response.Code != http.StatusInternalServerError {
			t.Errorf("status = %d, want %d", response.Code, http.StatusInternalServerError)
		}
	})

	t.Run("database write fails", func(t *testing.T) {
		t.Setenv("SPILLSERVER_IP", "127.0.0.1")
		manager := NewManager(nil, newMemoryDatabase(t, "matches"))
		// CouchDB reserves IDs beginning with "_", so the memory driver rejects this write.
		response := httptest.NewRecorder()
		manager.CreateMatch(response, httptest.NewRequest(http.MethodPost, "/match",
			strings.NewReader(`{"id":"_invalid","game":"tictactoe","players":["alice","bob"]}`)))
		if response.Code != http.StatusInternalServerError {
			t.Errorf("status = %d, want %d", response.Code, http.StatusInternalServerError)
		}
		if manager.session["_invalid"] != nil {
			t.Error("session was created even though the match document was not saved")
		}
	})
}

// TestFinishMatchPersistsWinnerAndStatus verifies a normal completion updates matchlogg.
func TestFinishMatchPersistsWinnerAndStatus(t *testing.T) {
	matches := newMemoryDatabase(t, "matches")
	_, err := matches.Put(context.Background(), "match-1", MatchDocument{
		ID:      "match-1",
		Game:    "tictactoe",
		Players: []string{"alice", "bob"},
		Status:  "active",
	})
	if err != nil {
		t.Fatal(err)
	}

	manager := NewManager(nil, matches)
	result := elo.MatchResult{Winner: "player1"}
	if err := manager.finishMatch(context.Background(), "match-1", result); err != nil {
		t.Fatalf("finishMatch() returned an error: %v", err)
	}

	var document MatchDocument
	if err := matches.Get(context.Background(), "match-1").ScanDoc(&document); err != nil {
		t.Fatalf("could not read updated match: %v", err)
	}
	if document.Status != "finished" || document.Winner != "player1" {
		t.Errorf("match status/winner = %q/%q, want finished/player1", document.Status, document.Winner)
	}
}

// TestFinishMatchKeepsFieldsItDoesNotKnow checks that finishing a match removes nothing else.
func TestFinishMatchKeepsFieldsItDoesNotKnow(t *testing.T) {
	matches := newMemoryDatabase(t, "matches")
	_, err := matches.Put(context.Background(), "match-1", map[string]any{
		"game":      "tictactoe",
		"players":   []string{"alice", "bob"},
		"status":    "active",
		"server":    "192.168.0.10:9090",
		"startedAt": "2026-01-01T12:00:00Z",
		"moves":     []int{4, 0, 8},
	})
	if err != nil {
		t.Fatal(err)
	}

	manager := NewManager(nil, matches)
	result := elo.MatchResult{
		Winner:        "player2",
		Player1OldElo: 1000, Player1NewElo: 975,
		Player2OldElo: 1000, Player2NewElo: 1025,
	}
	if err := manager.finishMatch(context.Background(), "match-1", result); err != nil {
		t.Fatalf("finishMatch() returned an error: %v", err)
	}

	var document map[string]any
	if err := matches.Get(context.Background(), "match-1").ScanDoc(&document); err != nil {
		t.Fatalf("could not read updated match: %v", err)
	}

	if document["status"] != "finished" || document["winner"] != "player2" {
		t.Errorf("status/winner = %v/%v, want finished/player2", document["status"], document["winner"])
	}
	if document["player1NewElo"] != float64(975) || document["player2NewElo"] != float64(1025) {
		t.Errorf("new ratings = %v/%v, want 975/1025", document["player1NewElo"], document["player2NewElo"])
	}
	if document["server"] != "192.168.0.10:9090" || document["game"] != "tictactoe" {
		t.Errorf("server/game = %v/%v were not kept", document["server"], document["game"])
	}
	if document["startedAt"] != "2026-01-01T12:00:00Z" {
		t.Errorf("startedAt was not kept: %v", document["startedAt"])
	}
	if moves, _ := document["moves"].([]any); len(moves) != 3 {
		t.Errorf("moves were not kept: %v", document["moves"])
	}
}

type testStatusError int

func (e testStatusError) Error() string {
	return "mock database response"
}

func (e testStatusError) HTTPStatus() int {
	return int(e)
}

// TestFinishMatchRetriesRevisionConflict ensures a conflict triggers one fresh read and retry.
func TestFinishMatchRetriesRevisionConflict(t *testing.T) {
	client, mock := mockdb.NewT(t)
	dbMock := mock.NewDB()
	mock.ExpectDB().WithName("matches").WillReturn(dbMock)
	matches := client.DB("matches")

	firstDocument := `{"_id":"match-1","_rev":"1-old","game":"tictactoe","players":["alice","bob"],"status":"active"}`
	secondDocument := `{"_id":"match-1","_rev":"2-new","game":"tictactoe","players":["alice","bob"],"status":"active"}`
	dbMock.ExpectGet().WithDocID("match-1").WillReturn(&driver.Document{
		Rev:  "1-old",
		Body: io.NopCloser(strings.NewReader(firstDocument)),
	})
	dbMock.ExpectPut().WithDocID("match-1").WillReturnError(testStatusError(http.StatusConflict))
	dbMock.ExpectGet().WithDocID("match-1").WillReturn(&driver.Document{
		Rev:  "2-new",
		Body: io.NopCloser(strings.NewReader(secondDocument)),
	})
	dbMock.ExpectPut().WithDocID("match-1").WillReturn("3-finished")

	manager := NewManager(nil, matches)
	result := elo.MatchResult{Winner: "player1"}
	if err := manager.finishMatch(context.Background(), "match-1", result); err != nil {
		t.Fatalf("finishMatch() did not retry the conflict: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("database expectations were not met: %v", err)
	}
}

// TestFinishMatchReturnsErrorForMissingDocument propagates a failed match lookup.
func TestFinishMatchReturnsErrorForMissingDocument(t *testing.T) {
	manager := NewManager(nil, newMemoryDatabase(t, "matches"))
	if err := manager.finishMatch(context.Background(), "missing", elo.MatchResult{Winner: "player1"}); err == nil {
		t.Fatal("expected missing match document to return an error")
	}
}
