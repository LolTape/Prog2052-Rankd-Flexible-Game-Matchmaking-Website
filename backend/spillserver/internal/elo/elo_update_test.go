package elo

import (
	"context"
	"net/http"
	"testing"

	"github.com/go-kivik/kivik/v4"
	_ "github.com/go-kivik/kivik/v4/x/memorydb"
)

// newUserDatabase creates an isolated in-memory user database for updater tests.
func newUserDatabase(t *testing.T) *kivik.DB {
	t.Helper()

	client, err := kivik.New("memory", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := client.CreateDB(context.Background(), "users"); err != nil {
		t.Fatal(err)
	}
	return client.DB("users")
}

// ratings is the userelos of a fixture user: game id -> rating.
type ratings map[string]GameElo

// storeUser adds a fixture user, with extra fields if given.
func storeUser(t *testing.T, db *kivik.DB, username string, elos ratings, extra map[string]interface{}) {
	t.Helper()

	doc := map[string]interface{}{
		"username": username,
		"password": "hash-of-" + username,
		"userelos": elos,
	}
	for field, value := range extra {
		doc[field] = value
	}

	if _, err := db.Put(context.Background(), username, doc); err != nil {
		t.Fatal(err)
	}
}

// loadUser reads a user document as it is stored.
func loadUser(t *testing.T, db *kivik.DB, username string) map[string]interface{} {
	t.Helper()

	var user map[string]interface{}
	if err := db.Get(context.Background(), username).ScanDoc(&user); err != nil {
		t.Fatal(err)
	}
	return user
}

// loadRatings reads the ratings of a user.
func loadRatings(t *testing.T, db *kivik.DB, username string) ratings {
	t.Helper()

	var user struct {
		UserElos ratings `json:"userelos"`
	}
	if err := db.Get(context.Background(), username).ScanDoc(&user); err != nil {
		t.Fatal(err)
	}
	return user.UserElos
}

// TestUpdateMatchChangesOnlyTheSelectedGame checks both game selection and outcome scoring.
func TestUpdateMatchChangesOnlyTheSelectedGame(t *testing.T) {
	tests := []struct {
		name    string
		game    string
		winner  string
		initial [2]ratings
		want    [2]ratings
	}{
		{
			name:   "tic tac toe win",
			game:   "ticTacToe",
			winner: "player1",
			initial: [2]ratings{
				{"ticTacToe": {Elo: 1000}, "battleship": {Elo: 1500}},
				{"ticTacToe": {Elo: 1000}, "battleship": {Elo: 500}},
			},
			want: [2]ratings{
				{"ticTacToe": {Elo: 1025, GamesPlayed: 1}, "battleship": {Elo: 1500}},
				{"ticTacToe": {Elo: 975, GamesPlayed: 1}, "battleship": {Elo: 500}},
			},
		},
		{
			name:   "battleship draw",
			game:   "battleship",
			winner: "draw",
			initial: [2]ratings{
				{"ticTacToe": {Elo: 1500}, "battleship": {Elo: 1000}},
				{"ticTacToe": {Elo: 500}, "battleship": {Elo: 1000}},
			},
			want: [2]ratings{
				{"ticTacToe": {Elo: 1500}, "battleship": {Elo: 1000, GamesPlayed: 1}},
				{"ticTacToe": {Elo: 500}, "battleship": {Elo: 1000, GamesPlayed: 1}},
			},
		},
		{
			name:   "player 2 wins",
			game:   "ticTacToe",
			winner: "player2",
			initial: [2]ratings{
				{"ticTacToe": {Elo: 1000, GamesPlayed: 60}},
				{"ticTacToe": {Elo: 1000, GamesPlayed: 20}},
			},
			want: [2]ratings{
				{"ticTacToe": {Elo: 990, GamesPlayed: 61}},
				{"ticTacToe": {Elo: 1015, GamesPlayed: 21}},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			users := newUserDatabase(t)
			storeUser(t, users, "alice", test.initial[0], nil)
			storeUser(t, users, "bob", test.initial[1], nil)

			updater := EloUpdater{Users: users}
			_, err := updater.UpdateMatch(context.Background(), MatchResult{
				Type:    test.game,
				Winner:  test.winner,
				Player1: "alice",
				Player2: "bob",
			})
			if err != nil {
				t.Fatalf("UpdateMatch() returned an error: %v", err)
			}

			for i, username := range []string{"alice", "bob"} {
				got := loadRatings(t, users, username)
				if len(got) != len(test.want[i]) {
					t.Errorf("%s has ratings for %d games, want %d: %+v", username, len(got), len(test.want[i]), got)
				}
				for game, want := range test.want[i] {
					if got[game] != want {
						t.Errorf("%s %s = %+v, want %+v", username, game, got[game], want)
					}
				}
			}
		})
	}
}

// TestUpdateMatchReturnsTheChange checks the ratings reported back to the caller.
func TestUpdateMatchReturnsTheChange(t *testing.T) {
	users := newUserDatabase(t)
	storeUser(t, users, "alice", ratings{"ticTacToe": {Elo: 1000}}, nil)
	storeUser(t, users, "bob", ratings{"ticTacToe": {Elo: 1000}}, nil)

	change, err := (&EloUpdater{Users: users}).UpdateMatch(context.Background(), MatchResult{
		Type: "ticTacToe", Winner: "player1", Player1: "alice", Player2: "bob",
	})
	if err != nil {
		t.Fatalf("UpdateMatch() returned an error: %v", err)
	}

	want := EloChange{Player1Old: 1000, Player1New: 1025, Player2Old: 1000, Player2New: 975}
	if *change != want {
		t.Errorf("change = %+v, want %+v", *change, want)
	}
}

// TestUpdateMatchStartsANewGameAtStartingElo covers a game the users have no rating for.
func TestUpdateMatchStartsANewGameAtStartingElo(t *testing.T) {
	users := newUserDatabase(t)
	storeUser(t, users, "alice", ratings{"ticTacToe": {Elo: 1200, GamesPlayed: 30}}, nil)
	storeUser(t, users, "bob", nil, nil) // no ratings at all

	change, err := (&EloUpdater{Users: users}).UpdateMatch(context.Background(), MatchResult{
		Type: "chess", Winner: "player1", Player1: "alice", Player2: "bob",
	})
	if err != nil {
		t.Fatalf("UpdateMatch() returned an error: %v", err)
	}

	// Two new players with the same rating: K = 50, expected score 0.5
	want := EloChange{
		Player1Old: StartingElo, Player1New: StartingElo + 25,
		Player2Old: StartingElo, Player2New: StartingElo - 25,
	}
	if *change != want {
		t.Errorf("change = %+v, want %+v", *change, want)
	}

	alice := loadRatings(t, users, "alice")
	if alice["chess"] != (GameElo{Elo: StartingElo + 25, GamesPlayed: 1}) {
		t.Errorf("alice chess = %+v", alice["chess"])
	}
	if alice["ticTacToe"] != (GameElo{Elo: 1200, GamesPlayed: 30}) {
		t.Errorf("alice's tic tac toe rating changed: %+v", alice["ticTacToe"])
	}

	bob := loadRatings(t, users, "bob")
	if bob["chess"] != (GameElo{Elo: StartingElo - 25, GamesPlayed: 1}) {
		t.Errorf("bob chess = %+v", bob["chess"])
	}
	if len(bob) != 1 {
		t.Errorf("bob should only have a rating for chess, got %+v", bob)
	}
}

// TestUpdateMatchKeepsEveryOtherField checks that saving a rating removes nothing else.
func TestUpdateMatchKeepsEveryOtherField(t *testing.T) {
	users := newUserDatabase(t)
	storeUser(t, users, "alice", ratings{"ticTacToe": {Elo: 1000}, "battleship": {Elo: 700, GamesPlayed: 3}}, map[string]interface{}{
		"friends": []string{"bob", "carol"},
		"profile": map[string]interface{}{"country": "NO"},
	})
	storeUser(t, users, "bob", ratings{"ticTacToe": {Elo: 1000}}, nil)

	// A field inside the rating that this server does not know
	alice := loadUser(t, users, "alice")
	alice["userelos"].(map[string]interface{})["ticTacToe"].(map[string]interface{})["highestElo"] = 1100
	if _, err := users.Put(context.Background(), "alice", alice); err != nil {
		t.Fatal(err)
	}

	_, err := (&EloUpdater{Users: users}).UpdateMatch(context.Background(), MatchResult{
		Type: "ticTacToe", Winner: "player1", Player1: "alice", Player2: "bob",
	})
	if err != nil {
		t.Fatalf("UpdateMatch() returned an error: %v", err)
	}

	got := loadUser(t, users, "alice")
	if got["username"] != "alice" || got["password"] != "hash-of-alice" {
		t.Errorf("username or password changed: %v / %v", got["username"], got["password"])
	}

	friends, _ := got["friends"].([]interface{})
	if len(friends) != 2 || friends[0] != "bob" || friends[1] != "carol" {
		t.Errorf("friends were not kept: %v", got["friends"])
	}

	profile, _ := got["profile"].(map[string]interface{})
	if profile["country"] != "NO" {
		t.Errorf("profile was not kept: %v", got["profile"])
	}

	elos := got["userelos"].(map[string]interface{})
	ticTacToe := elos["ticTacToe"].(map[string]interface{})
	if ticTacToe["elo"] != float64(1025) || ticTacToe["gamesPlayed"] != float64(1) {
		t.Errorf("tic tac toe rating = %v", ticTacToe)
	}
	if ticTacToe["highestElo"] != float64(1100) {
		t.Errorf("the extra field inside the rating was not kept: %v", ticTacToe)
	}

	battleship := elos["battleship"].(map[string]interface{})
	if battleship["elo"] != float64(700) || battleship["gamesPlayed"] != float64(3) {
		t.Errorf("battleship rating changed: %v", battleship)
	}
}

// TestUpdateMatchRejectsInvalidResultsWithoutChangingUsers covers results that cannot be rated.
func TestUpdateMatchRejectsInvalidResultsWithoutChangingUsers(t *testing.T) {
	tests := []struct {
		name   string
		result MatchResult
	}{
		{
			name: "missing game",
			result: MatchResult{
				Type: " ", Winner: "player1", Player1: "alice", Player2: "bob",
			},
		},
		{
			name: "unsupported winner",
			result: MatchResult{
				Type: "ticTacToe", Winner: "alice", Player1: "alice", Player2: "bob",
			},
		},
		{
			name: "a player against themselves",
			result: MatchResult{
				Type: "ticTacToe", Winner: "player1", Player1: "alice", Player2: "alice",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			users := newUserDatabase(t)
			storeUser(t, users, "alice", ratings{"ticTacToe": {Elo: 1000}}, nil)
			storeUser(t, users, "bob", ratings{"ticTacToe": {Elo: 1000}}, nil)

			_, err := (&EloUpdater{Users: users}).UpdateMatch(context.Background(), test.result)
			if err == nil {
				t.Fatal("expected invalid result to be rejected")
			}
			for _, username := range []string{"alice", "bob"} {
				got := loadRatings(t, users, username)
				if got["ticTacToe"] != (GameElo{Elo: 1000}) || len(got) != 1 {
					t.Errorf("%s ratings changed after invalid result: %+v", username, got)
				}
			}
		})
	}
}

// TestUpdateMatchReturnsErrorWhenPlayerIsMissing checks lookup failures are returned to the caller.
func TestUpdateMatchReturnsErrorWhenPlayerIsMissing(t *testing.T) {
	users := newUserDatabase(t)
	storeUser(t, users, "alice", ratings{"ticTacToe": {Elo: 1000}}, nil)

	_, err := (&EloUpdater{Users: users}).UpdateMatch(context.Background(), MatchResult{
		Type: "ticTacToe", Winner: "player1", Player1: "alice", Player2: "missing",
	})
	if err == nil {
		t.Fatal("expected missing opponent to return an error")
	}

	// alice is not changed when the match cannot be rated
	if got := loadRatings(t, users, "alice"); got["ticTacToe"] != (GameElo{Elo: 1000}) {
		t.Errorf("alice's rating changed: %+v", got["ticTacToe"])
	}
}

// changedMeanwhile is a user database where somebody else saves the user
// just before the updater does, so the updater's save gets a 409.
type changedMeanwhile struct {
	*kivik.DB
	t        *testing.T
	username string
	change   func(doc map[string]interface{})
	times    int // saves that are beaten to it
	puts     int // saves the updater tried
}

func (c *changedMeanwhile) Put(ctx context.Context, docID string, doc interface{}, options ...kivik.Option) (string, error) {
	if docID == c.username {
		c.puts++
		if c.times > 0 {
			c.times--

			var current map[string]interface{}
			if err := c.DB.Get(ctx, docID).ScanDoc(&current); err != nil {
				c.t.Fatal(err)
			}
			c.change(current)
			if _, err := c.DB.Put(ctx, docID, current); err != nil {
				c.t.Fatal(err)
			}
		}
	}
	return c.DB.Put(ctx, docID, doc, options...)
}

// TestUpdateMatchKeepsAChangeMadeDuringTheSave checks that neither change is lost.
func TestUpdateMatchKeepsAChangeMadeDuringTheSave(t *testing.T) {
	users := newUserDatabase(t)
	storeUser(t, users, "alice", ratings{"ticTacToe": {Elo: 1000}}, nil)
	storeUser(t, users, "bob", ratings{"ticTacToe": {Elo: 1000}}, nil)

	db := &changedMeanwhile{
		DB: users, t: t, username: "alice", times: 1,
		change: func(doc map[string]interface{}) { doc["password"] = "new-password-hash" },
	}

	change, err := (&EloUpdater{Users: users, db: db}).UpdateMatch(context.Background(), MatchResult{
		Type: "ticTacToe", Winner: "player1", Player1: "alice", Player2: "bob",
	})
	if err != nil {
		t.Fatalf("UpdateMatch() returned an error: %v", err)
	}
	if db.puts != 2 {
		t.Errorf("alice was saved %d times, want 2 (one refused, one retry)", db.puts)
	}

	want := EloChange{Player1Old: 1000, Player1New: 1025, Player2Old: 1000, Player2New: 975}
	if *change != want {
		t.Errorf("change = %+v, want %+v", *change, want)
	}

	alice := loadUser(t, users, "alice")
	if alice["password"] != "new-password-hash" {
		t.Errorf("the new password was overwritten by the rating update: %v", alice["password"])
	}
	if got := loadRatings(t, users, "alice")["ticTacToe"]; got != (GameElo{Elo: 1025, GamesPlayed: 1}) {
		t.Errorf("alice's rating = %+v, want 1025 after one game", got)
	}
	if got := loadRatings(t, users, "bob")["ticTacToe"]; got != (GameElo{Elo: 975, GamesPlayed: 1}) {
		t.Errorf("bob's rating = %+v, want 975 after one game", got)
	}
}

// TestUpdateMatchGivesUpAfterTwoRefusedSaves checks that the save is not retried forever.
func TestUpdateMatchGivesUpAfterTwoRefusedSaves(t *testing.T) {
	users := newUserDatabase(t)
	storeUser(t, users, "alice", ratings{"ticTacToe": {Elo: 1000}}, nil)
	storeUser(t, users, "bob", ratings{"ticTacToe": {Elo: 1000}}, nil)

	counter := 0
	db := &changedMeanwhile{
		DB: users, t: t, username: "alice", times: 5,
		change: func(doc map[string]interface{}) { counter++; doc["counter"] = counter },
	}

	_, err := (&EloUpdater{Users: users, db: db}).UpdateMatch(context.Background(), MatchResult{
		Type: "ticTacToe", Winner: "player1", Player1: "alice", Player2: "bob",
	})
	if err == nil {
		t.Fatal("expected an error when the user document keeps changing")
	}
	if status := kivik.HTTPStatus(err); status != http.StatusConflict {
		t.Errorf("error status = %d, want %d: %v", status, http.StatusConflict, err)
	}
	if db.puts != 2 {
		t.Errorf("alice was saved %d times, want 2", db.puts)
	}
	if got := loadRatings(t, users, "alice")["ticTacToe"]; got != (GameElo{Elo: 1000}) {
		t.Errorf("alice's rating changed although the save was refused: %+v", got)
	}
}

// TestRatingOf covers how a rating is read from a user document.
func TestRatingOf(t *testing.T) {
	user := userDocument{
		"userelos": map[string]interface{}{
			"ticTacToe": map[string]interface{}{"elo": float64(1234), "gamesPlayed": float64(7)},
			"zero":      map[string]interface{}{"elo": float64(0), "gamesPlayed": float64(2)},
			"halfEmpty": map[string]interface{}{},
			"broken":    "not a rating",
		},
	}

	tests := map[string]GameElo{
		"ticTacToe": {Elo: 1234, GamesPlayed: 7},
		"zero":      {Elo: 0, GamesPlayed: 2}, // a stored 0 is a rating
		"halfEmpty": {Elo: StartingElo},
		"broken":    {Elo: StartingElo},
		"chess":     {Elo: StartingElo}, // never played
	}
	for game, want := range tests {
		if got := ratingOf(user, game); got != want {
			t.Errorf("ratingOf(%q) = %+v, want %+v", game, got, want)
		}
	}

	if got := ratingOf(userDocument{}, "chess"); got != (GameElo{Elo: StartingElo}) {
		t.Errorf("a user without userelos should start at StartingElo, got %+v", got)
	}
}
