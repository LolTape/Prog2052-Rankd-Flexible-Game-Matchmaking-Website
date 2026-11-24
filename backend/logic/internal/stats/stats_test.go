package stats

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"logic/internal/auth"

	"github.com/go-kivik/kivik/v4"
	"github.com/go-kivik/kivik/v4/driver"
	"github.com/go-kivik/kivik/v4/mockdb"
	_ "github.com/go-kivik/kivik/v4/x/memorydb"
)

func newSessionDB(t *testing.T) *kivik.DB {
	t.Helper()

	client, err := kivik.New("memory", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := client.CreateDB(context.Background(), "sessions"); err != nil {
		t.Fatal(err)
	}

	sessions := client.DB("sessions")
	session := auth.Session{
		Username:  "alice",
		ExpiryAt:  time.Now().Add(time.Hour),
		SessionId: "test-session",
	}
	if _, err := sessions.Put(context.Background(), session.SessionId, session); err != nil {
		t.Fatal(err)
	}
	return sessions
}

func TestUserStatsFiltersMatchesAndCalculatesWinRate(t *testing.T) {
	sessionDB := newSessionDB(t)

	client, mock := mockdb.NewT(t)
	dbMock := mock.NewDB()
	mock.ExpectDB().WithName("statistikk").WillReturn(dbMock)

	rows := mockdb.NewRows().
		AddRow(&driver.Row{Doc: strings.NewReader(
			`{"_id":"win","game":"ticTacToe","players":["alice","bob"],"winner":"player1","status":"finished","player1OldElo":1000,"player1NewElo":1025,"player2OldElo":900,"player2NewElo":875}`,
		)}).
		AddRow(&driver.Row{Doc: strings.NewReader(
			`{"_id":"loss","game":"ticTacToe","players":["carol","alice"],"winner":"player1","status":"finished","player1OldElo":1200,"player1NewElo":1225,"player2OldElo":1300,"player2NewElo":1275}`,
		)}).
		AddRow(&driver.Row{Doc: strings.NewReader(
			`{"_id":"draw","game":"ticTacToe","players":["alice","dave"],"winner":"draw","status":"finished"}`,
		)}).
		AddRow(&driver.Row{Doc: strings.NewReader(
			`{"_id":"not-player","game":"ticTacToe","players":["erin","frank"],"winner":"player2","status":"finished"}`,
		)}).
		AddRow(&driver.Row{Doc: strings.NewReader(
			`{"_id":"active","game":"ticTacToe","players":["alice","george"],"winner":"player1","status":"active"}`,
		)})
	dbMock.ExpectFind().
		WithQuery(map[string]interface{}{
			"selector": map[string]interface{}{
				"game": "ticTacToe",
				"players": map[string]interface{}{
					"$elemMatch": map[string]interface{}{
						"$eq": "alice",
					},
				},
			},
			"limit": statsPageSize,
		}).
		WillReturn(rows)

	handler := &Handler{
		Auth:       auth.Handler{Sessions: sessionDB},
		Statistikk: client.DB("statistikk"),
	}
	request := httptest.NewRequest(http.MethodGet, "/api/statistics?game_id=ticTacToe", nil)
	request.AddCookie(&http.Cookie{Name: "sessionToken", Value: "test-session"})
	response := httptest.NewRecorder()

	handler.UserStats(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}

	var got StatsResponse
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatalf("invalid response JSON: %v", err)
	}

	if got.GameId != "ticTacToe" {
		t.Errorf("gameId = %q, want %q", got.GameId, "ticTacToe")
	}
	if got.TotalGamesPlayed != 3 {
		t.Errorf("totalGamesPlayed = %d, want 3", got.TotalGamesPlayed)
	}
	if math.Abs(got.WinRate-(1.0/3.0)) > 1e-9 {
		t.Errorf("winRate = %v, want %v", got.WinRate, 1.0/3.0)
	}
	if len(got.Matches) != 3 {
		t.Fatalf("got %d matches, want 3: %+v", len(got.Matches), got.Matches)
	}

	want := map[string]MatchStats{
		"win": {
			MatchID:       "win",
			Opponent:      "bob",
			Result:        "win",
			Player1OldElo: 1000,
			Player1NewElo: 1025,
			Player2OldElo: 900,
			Player2NewElo: 875,
			UserElo:       &EloChange{Old: 1000, New: 1025},
		},
		"loss": {
			MatchID:       "loss",
			Opponent:      "carol",
			Result:        "loss",
			Player1OldElo: 1200,
			Player1NewElo: 1225,
			Player2OldElo: 1300,
			Player2NewElo: 1275,
			UserElo:       &EloChange{Old: 1300, New: 1275},
		},
		"draw": {
			MatchID:  "draw",
			Opponent: "dave",
			Result:   "draw",
		},
	}
	for _, match := range got.Matches {
		expected, ok := want[match.MatchID]
		if !ok {
			t.Errorf("unexpected match in response: %+v", match)
			continue
		}
		if !reflect.DeepEqual(match, expected) {
			t.Errorf("match %q = %+v, want %+v", match.MatchID, match, expected)
		}
	}
}

func TestUserStatsRequiresAuthenticatedSession(t *testing.T) {
	handler := &Handler{
		Auth: auth.Handler{},
	}
	request := httptest.NewRequest(http.MethodGet, "/api/statistics?game_id=ticTacToe", nil)
	response := httptest.NewRecorder()

	handler.UserStats(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func TestArchiveMatchUsesCouchDBSelector(t *testing.T) {
	client, mock := mockdb.NewT(t)
	dbMock := mock.NewDB()
	mock.ExpectDB().WithName("matchlogg").WillReturn(dbMock)
	dbMock.ExpectFind().
		WithQuery(map[string]interface{}{
			"selector": map[string]interface{}{"status": "finished"},
		}).
		WillReturn(mockdb.NewRows())

	handler := &Handler{Matchlogg: client.DB("matchlogg")}
	if err := handler.ArchiveMatch(context.Background()); err != nil {
		t.Fatalf("ArchiveMatch returned an error: %v", err)
	}
}

// newMatchDB creates an isolated in-memory database for match documents.
func newMatchDB(t *testing.T, name string) *kivik.DB {
	t.Helper()

	client, err := kivik.New("memory", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := client.CreateDB(context.Background(), name); err != nil {
		t.Fatal(err)
	}
	return client.DB(name)
}

// TestSaveToStatistikkCopiesTheWholeDocument checks that archiving a match keeps every field.
func TestSaveToStatistikkCopiesTheWholeDocument(t *testing.T) {
	handler := &Handler{Statistikk: newMatchDB(t, "statistikk")}

	match := map[string]interface{}{
		"_id":           "match-1",
		"_rev":          "7-revision-from-matchlogg",
		"game":          "ticTacToe",
		"players":       []interface{}{"alice", "bob"},
		"status":        "finished",
		"winner":        "player1",
		"server":        "192.168.0.10:8080",
		"player1OldElo": float64(1000),
		"player1NewElo": float64(1025),
		"player2OldElo": float64(1000),
		"player2NewElo": float64(975),
		"startedAt":     "2026-01-01T12:00:00Z",
	}

	if err := handler.SaveToStatistikk(context.Background(), "match-1", match); err != nil {
		t.Fatalf("SaveToStatistikk returned an error: %v", err)
	}

	var archived map[string]interface{}
	if err := handler.Statistikk.Get(context.Background(), "match-1").ScanDoc(&archived); err != nil {
		t.Fatalf("could not read the archived match: %v", err)
	}

	for field, want := range match {
		if field == "_rev" {
			continue
		}
		got, ok := archived[field]
		if !ok {
			t.Errorf("%s was lost when the match was archived", field)
			continue
		}
		gotJSON, _ := json.Marshal(got)
		wantJSON, _ := json.Marshal(want)
		if string(gotJSON) != string(wantJSON) {
			t.Errorf("%s = %s, want %s", field, gotJSON, wantJSON)
		}
	}
	if archived["_rev"] == "7-revision-from-matchlogg" {
		t.Error("the archived match kept the revision it had in matchlogg")
	}
	if match["_rev"] != "7-revision-from-matchlogg" {
		t.Error("SaveToStatistikk changed the match it was given")
	}

	// Still readable as a Match
	var typed Match
	if err := handler.Statistikk.Get(context.Background(), "match-1").ScanDoc(&typed); err != nil {
		t.Fatalf("could not read the archived match as a Match: %v", err)
	}
	if typed.Winner != "player1" || typed.Player1NewElo == nil || *typed.Player1NewElo != 1025 || len(typed.Players) != 2 {
		t.Errorf("archived match = %+v", typed)
	}
}

// TestSaveToStatistikkLeavesAnArchivedMatchAlone checks that archiving twice does not overwrite the copy.
func TestSaveToStatistikkLeavesAnArchivedMatchAlone(t *testing.T) {
	handler := &Handler{Statistikk: newMatchDB(t, "statistikk")}

	first := map[string]interface{}{"_id": "match-1", "status": "finished", "winner": "player1"}
	if err := handler.SaveToStatistikk(context.Background(), "match-1", first); err != nil {
		t.Fatalf("SaveToStatistikk returned an error: %v", err)
	}

	second := map[string]interface{}{"_id": "match-1", "status": "finished", "winner": "player2"}
	if err := handler.SaveToStatistikk(context.Background(), "match-1", second); err != nil {
		t.Fatalf("archiving the same match again returned an error: %v", err)
	}

	var archived Match
	if err := handler.Statistikk.Get(context.Background(), "match-1").ScanDoc(&archived); err != nil {
		t.Fatal(err)
	}
	if archived.Winner != "player1" {
		t.Errorf("the archived match was overwritten: winner = %q, want player1", archived.Winner)
	}
}
