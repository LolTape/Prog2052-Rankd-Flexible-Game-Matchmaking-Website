package stats

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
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
			`{"_id":"win","game":"ticTacToe","players":["alice","bob"],"winner":"player1","status":"finished"}`,
		)}).
		AddRow(&driver.Row{Doc: strings.NewReader(
			`{"_id":"loss","game":"ticTacToe","players":["carol","alice"],"winner":"player1","status":"finished"}`,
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
			"selector": map[string]interface{}{"game": "ticTacToe"},
			"limit":    statsPageSize,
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
		"win":  {MatchID: "win", Opponent: "bob", Result: "win"},
		"loss": {MatchID: "loss", Opponent: "carol", Result: "loss"},
		"draw": {MatchID: "draw", Opponent: "dave", Result: "draw"},
	}
	for _, match := range got.Matches {
		expected, ok := want[match.MatchID]
		if !ok {
			t.Errorf("unexpected match in response: %+v", match)
			continue
		}
		if match != expected {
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
