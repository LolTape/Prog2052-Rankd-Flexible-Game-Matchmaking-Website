package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"logic/internal/consts"
)

// TestStartingRatings checks that a new user starts at startingElo in every game.
func TestStartingRatings(t *testing.T) {
	got := startingRatings([]string{"ticTacToe", "battleship", "chess"})
	want := map[string]GameElo{
		"ticTacToe":  {Elo: startingElo},
		"battleship": {Elo: startingElo},
		"chess":      {Elo: startingElo},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("startingRatings() = %+v, want %+v", got, want)
	}

	// Empty, not nil, so it is saved as {}
	if got := startingRatings(nil); got == nil || len(got) != 0 {
		t.Errorf("startingRatings(nil) = %#v, want an empty map", got)
	}
}

// TestWithMissingGames checks how the ratings of a user are filled in.
func TestWithMissingGames(t *testing.T) {
	stored := map[string]GameElo{
		"ticTacToe": {Elo: 1200, GamesPlayed: 30},
		"retired":   {Elo: 900, GamesPlayed: 5}, // no longer in the games database
	}

	got := withMissingGames(stored, []string{"ticTacToe", "battleship"})
	want := map[string]GameElo{
		"ticTacToe":  {Elo: 1200, GamesPlayed: 30},
		"battleship": {Elo: startingElo},
		"retired":    {Elo: 900, GamesPlayed: 5},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("withMissingGames() = %+v, want %+v", got, want)
	}

	// The ratings that were passed in are not changed
	if len(stored) != 2 {
		t.Errorf("the stored ratings were changed: %+v", stored)
	}

	if got := withMissingGames(nil, nil); got == nil || len(got) != 0 {
		t.Errorf("withMissingGames(nil, nil) = %#v, want an empty map", got)
	}
}

// meProfile calls /api/me for a logged in user and returns the profile.
func meProfile(t *testing.T, handler *Handler, username string) Profile {
	t.Helper()

	session := Session{Username: username, SessionId: "session-of-" + username, ExpiryAt: time.Now().Add(time.Hour)}
	putSession(t, handler.Sessions, session)

	request := httptest.NewRequest(http.MethodGet, consts.ME_PATH, nil)
	request.AddCookie(&http.Cookie{Name: "sessionToken", Value: session.SessionId})
	response := httptest.NewRecorder()
	handler.MeHandler(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, response.Code, response.Body)
	}

	var profile Profile
	if err := json.NewDecoder(response.Body).Decode(&profile); err != nil {
		t.Fatalf("could not decode profile: %v", err)
	}
	return profile
}

// TestMeHandlerShowsStartingEloForUnplayedGames covers a game added after the user registered.
func TestMeHandlerShowsStartingEloForUnplayedGames(t *testing.T) {
	handler := newMemoryHandler(t)
	games, gamesDatabase := newGamesDatabase(t, testGames...)
	handler.Games = games

	_, err := handler.Db.Put(context.Background(), "alice", map[string]interface{}{
		"username": "alice",
		"password": "hash",
		"userelos": map[string]interface{}{
			"ticTacToe":  map[string]interface{}{"elo": 1200, "gamesPlayed": 30},
			"battleship": map[string]interface{}{"elo": 480, "gamesPlayed": 2},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	var before map[string]interface{}
	if err := handler.Db.Get(context.Background(), "alice").ScanDoc(&before); err != nil {
		t.Fatal(err)
	}

	// The game is added after alice registered
	gamesDatabase.add("chess")

	profile := meProfile(t, handler, "alice")

	want := map[string]GameElo{
		"ticTacToe":  {Elo: 1200, GamesPlayed: 30},
		"battleship": {Elo: 480, GamesPlayed: 2},
		"chess":      {Elo: startingElo},
	}
	if !reflect.DeepEqual(profile.Elo, want) {
		t.Errorf("profile ratings = %+v, want %+v", profile.Elo, want)
	}

	// Reading the profile must not save anything
	var stored map[string]interface{}
	if err := handler.Db.Get(context.Background(), "alice").ScanDoc(&stored); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(stored, before) {
		t.Errorf("the user document was changed by /api/me:\n got %v\nwant %v", stored, before)
	}
}

// TestMeHandlerWithoutRatings covers a user document that has no ratings.
func TestMeHandlerWithoutRatings(t *testing.T) {
	handler := newMemoryHandler(t)
	if _, err := handler.Db.Put(context.Background(), "alice", User{Username: "alice"}); err != nil {
		t.Fatal(err)
	}

	profile := meProfile(t, handler, "alice")

	want := map[string]GameElo{
		"ticTacToe":  {Elo: startingElo},
		"battleship": {Elo: startingElo},
	}
	if !reflect.DeepEqual(profile.Elo, want) {
		t.Errorf("profile ratings = %+v, want %+v", profile.Elo, want)
	}
}

// TestMeHandlerWithoutGamesDatabase checks that the profile works when the games cannot be read.
func TestMeHandlerWithoutGamesDatabase(t *testing.T) {
	handler := newMemoryHandler(t)
	handler.Games = nil
	if _, err := handler.Db.Put(context.Background(), "alice", User{
		Username: "alice",
		UserElos: map[string]GameElo{"ticTacToe": {Elo: 1200, GamesPlayed: 30}},
	}); err != nil {
		t.Fatal(err)
	}

	profile := meProfile(t, handler, "alice")

	want := map[string]GameElo{"ticTacToe": {Elo: 1200, GamesPlayed: 30}}
	if !reflect.DeepEqual(profile.Elo, want) {
		t.Errorf("profile ratings = %+v, want %+v", profile.Elo, want)
	}
}

// TestRegisterHandlerGivesRatingsForTheGamesInTheDatabase checks that the games are read when a user registers.
func TestRegisterHandlerGivesRatingsForTheGamesInTheDatabase(t *testing.T) {
	handler := newMemoryHandler(t)
	games, gamesDatabase := newGamesDatabase(t, testGames...)
	handler.Games = games
	gamesDatabase.add("chess")

	// A client cannot choose its own ratings
	request := httptest.NewRequest(http.MethodPost, consts.REGISTER_PATH, strings.NewReader(
		`{"username":"alice","password":"secret123","userelos":{"ticTacToe":{"elo":3000,"gamesPlayed":99},"madeUp":{"elo":1}}}`,
	))
	response := httptest.NewRecorder()
	handler.RegisterHandler(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, response.Code, response.Body)
	}

	var user User
	if err := handler.Db.Get(context.Background(), "alice").ScanDoc(&user); err != nil {
		t.Fatalf("could not read registered user: %v", err)
	}

	want := map[string]GameElo{
		"ticTacToe":  {Elo: startingElo},
		"battleship": {Elo: startingElo},
		"chess":      {Elo: startingElo},
	}
	if !reflect.DeepEqual(user.UserElos, want) {
		t.Errorf("ratings of the new user = %+v, want %+v", user.UserElos, want)
	}
}

// TestRegisterHandlerWorksWithoutGamesDatabase checks that a user can register when the games cannot be read.
func TestRegisterHandlerWorksWithoutGamesDatabase(t *testing.T) {
	handler := newMemoryHandler(t)
	handler.Games = nil

	request := httptest.NewRequest(http.MethodPost, consts.REGISTER_PATH,
		strings.NewReader(`{"username":"alice","password":"secret123"}`))
	response := httptest.NewRecorder()
	handler.RegisterHandler(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, response.Code, response.Body)
	}

	var stored map[string]interface{}
	if err := handler.Db.Get(context.Background(), "alice").ScanDoc(&stored); err != nil {
		t.Fatalf("could not read registered user: %v", err)
	}
	ratings, ok := stored["userelos"].(map[string]interface{})
	if !ok || len(ratings) != 0 {
		t.Errorf("userelos = %#v, want an empty object", stored["userelos"])
	}
}
