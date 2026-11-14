package games

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-kivik/kivik/v4"
	"github.com/go-kivik/kivik/v4/driver"
	"github.com/go-kivik/kivik/v4/mockdb"
)

// newMockHandler returns a handler whose games database answers AllDocs with
// the given document bodies.
func newMockHandler(t *testing.T, docs ...string) *Handler {
	t.Helper()

	client, mock := mockdb.NewT(t)
	dbMock := mock.NewDB()
	mock.ExpectDB().WithName("games").WillReturn(dbMock)

	rows := mockdb.NewRows()
	for _, doc := range docs {
		rows.AddRow(&driver.Row{Doc: strings.NewReader(doc)})
	}
	dbMock.ExpectAllDocs().WithOptions(kivik.IncludeDocs()).WillReturn(rows)

	return &Handler{Db: client.DB("games")}
}

// TestGamesHandlerListsGamesInOrder checks the fields, the sorting, the name
// fallback and that design documents are left out.
func TestGamesHandlerListsGamesInOrder(t *testing.T) {
	h := newMockHandler(t,
		`{"_id":"_design/views","views":{}}`,
		`{"_id":"battleship","_rev":"1-a","name":"Battleship","description":"Sink the fleet","order":2}`,
		`{"_id":"ticTacToe","_rev":"1-b","name":"Tic-Tac-Toe","description":"Three in a row","module":"tic-tac-toe","turnSeconds":30,"order":1}`,
		`{"_id":"chess","_rev":"1-c","order":3}`,
	)

	rec := httptest.NewRecorder()
	h.GamesHandler(rec, httptest.NewRequest(http.MethodGet, "/api/games", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var got []Game
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("invalid JSON %q: %v", rec.Body.String(), err)
	}

	want := []Game{
		{ID: "ticTacToe", Name: "Tic-Tac-Toe", Description: "Three in a row", Module: "tic-tac-toe", TurnSeconds: 30, Order: 1},
		{ID: "battleship", Name: "Battleship", Description: "Sink the fleet", Order: 2},
		{ID: "chess", Name: "chess", Order: 3},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d games, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("game %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

// TestGamesHandlerReturnsEmptyListAndRejectsOtherMethods checks the edge cases.
func TestGamesHandlerReturnsEmptyListAndRejectsOtherMethods(t *testing.T) {
	h := newMockHandler(t)

	rec := httptest.NewRecorder()
	h.GamesHandler(rec, httptest.NewRequest(http.MethodGet, "/api/games", nil))
	if body := rec.Body.String(); body != "[]\n" {
		t.Errorf("empty database body = %q, want %q", body, "[]\n")
	}

	rec = httptest.NewRecorder()
	h.GamesHandler(rec, httptest.NewRequest(http.MethodPost, "/api/games", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}
