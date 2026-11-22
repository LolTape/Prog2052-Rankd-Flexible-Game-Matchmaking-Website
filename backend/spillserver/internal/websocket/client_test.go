package websocket

import (
	"context"
	"encoding/json"
	"testing"

	"spillserver/internal/elo"

	"github.com/go-kivik/kivik/v4"
)

// TestHandleMatchResultDoesNotClaimSessionForInvalidResults checks invalid results do not strand a session.
func TestHandleMatchResultDoesNotClaimSessionForInvalidResults(t *testing.T) {
	tests := []struct {
		name    string
		payload json.RawMessage
	}{
		{name: "invalid JSON", payload: json.RawMessage(`{"type":`)},
		{name: "unsupported winner", payload: json.RawMessage(`{"type":"ticTacToe","winner":"alice","player1":"alice","player2":"bob"}`)},
		{name: "missing winner", payload: json.RawMessage(`{"type":"ticTacToe","player1":"alice","player2":"bob"}`)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			manager := NewManager(nil, nil)
			session := &Session{ID: "match-1", Game: "ticTacToe", PlayerIDs: [2]string{"alice", "bob"}}
			manager.session[session.ID] = session
			client := &Client{manager: manager, session: session}

			client.handleMatchResult(test.payload)

			if session.Finished {
				t.Error("invalid result marked the session finished")
			}
			if manager.session[session.ID] != session {
				t.Error("invalid result unexpectedly removed the session")
			}
		})
	}
}

// TestHandleMatchResultUpdatesEloAndFinishesMatchOnce verifies result persistence and duplicate suppression.
func TestHandleMatchResultUpdatesEloAndFinishesMatchOnce(t *testing.T) {
	users := newMemoryDatabase(t, "users")
	matches := newMemoryDatabase(t, "matches")
	for _, username := range []string{"alice", "bob"} {
		_, err := users.Put(context.Background(), username, map[string]any{
			"username": username,
			"userelos": map[string]any{
				"ticTacToe":  map[string]any{"elo": 1000, "gamesPlayed": 0},
				"battleship": map[string]any{"elo": 500, "gamesPlayed": 4},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := matches.Put(context.Background(), "match-1", MatchDocument{
		ID:      "match-1",
		Game:    "ticTacToe",
		Players: []string{"alice", "bob"},
		Status:  "active",
	})
	if err != nil {
		t.Fatal(err)
	}

	manager := NewManager(users, matches)
	session := &Session{
		ID:        "match-1",
		Game:      "ticTacToe",
		PlayerIDs: [2]string{"alice", "bob"},
	}
	manager.session[session.ID] = session
	client := &Client{manager: manager, session: session}
	resultData, err := json.Marshal(elo.MatchResult{
		Type:    "ticTacToe",
		Winner:  "player1",
		Player1: "alice",
		Player2: "bob",
	})
	if err != nil {
		t.Fatal(err)
	}
	result := json.RawMessage(resultData)

	client.handleMatchResult(result)
	client.handleMatchResult(json.RawMessage(`{"type":"ticTacToe","winner":"player2","player1":"alice","player2":"bob"}`))

	if !session.Finished {
		t.Error("valid result did not mark the session finished")
	}
	if manager.session[session.ID] != nil {
		t.Error("finished match remained in the manager")
	}

	for username, wantElo := range map[string]int{"alice": 1025, "bob": 975} {
		var user struct {
			UserElos struct {
				TicTacToe struct {
					Elo         int `json:"elo"`
					GamesPlayed int `json:"gamesPlayed"`
				} `json:"ticTacToe"`
				Battleship struct {
					Elo         int `json:"elo"`
					GamesPlayed int `json:"gamesPlayed"`
				} `json:"battleship"`
			} `json:"userelos"`
		}
		if err := users.Get(context.Background(), username).ScanDoc(&user); err != nil {
			t.Fatalf("could not read user %s: %v", username, err)
		}
		if user.UserElos.TicTacToe.Elo != wantElo || user.UserElos.TicTacToe.GamesPlayed != 1 {
			t.Errorf("%s tic tac toe stats = %+v, want Elo %d and one game",
				username, user.UserElos.TicTacToe, wantElo)
		}
		if user.UserElos.Battleship.Elo != 500 || user.UserElos.Battleship.GamesPlayed != 4 {
			t.Errorf("%s battleship stats changed unexpectedly: %+v", username, user.UserElos.Battleship)
		}
	}

	var match MatchDocument
	if err := matches.Get(context.Background(), "match-1").ScanDoc(&match); err != nil {
		t.Fatalf("could not read completed match: %v", err)
	}
	if match.Status != "finished" || match.Winner != "player1" {
		t.Errorf("match status/winner = %q/%q, want finished/player1", match.Status, match.Winner)
	}
}

// userRatings reads the ratings of a user: game id -> rating.
func userRatings(t *testing.T, users *kivik.DB, username string) map[string]elo.GameElo {
	t.Helper()

	var user struct {
		UserElos map[string]elo.GameElo `json:"userelos"`
	}
	if err := users.Get(context.Background(), username).ScanDoc(&user); err != nil {
		t.Fatalf("could not read user %s: %v", username, err)
	}
	return user.UserElos
}

// TestHandleMatchResultTakesGameAndPlayersFromTheMatch checks that the browser only decides the winner.
func TestHandleMatchResultTakesGameAndPlayersFromTheMatch(t *testing.T) {
	users := newMemoryDatabase(t, "users")
	matches := newMemoryDatabase(t, "matches")
	for _, username := range []string{"alice", "bob", "carol", "dave"} {
		_, err := users.Put(context.Background(), username, map[string]any{
			"username": username,
			"userelos": map[string]any{
				"ticTacToe":  map[string]any{"elo": 1000, "gamesPlayed": 0},
				"battleship": map[string]any{"elo": 1000, "gamesPlayed": 0},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := matches.Put(context.Background(), "match-1", MatchDocument{
		ID:      "match-1",
		Game:    "ticTacToe",
		Players: []string{"alice", "bob"},
		Status:  "active",
	})
	if err != nil {
		t.Fatal(err)
	}

	manager := NewManager(users, matches)
	session := &Session{ID: "match-1", Game: "ticTacToe", PlayerIDs: [2]string{"alice", "bob"}}
	manager.session[session.ID] = session
	client := &Client{manager: manager, session: session}

	// alice's browser claims a win in another game, between two other users
	client.handleMatchResult(json.RawMessage(
		`{"type":"battleship","winner":"player1","player1":"carol","player2":"dave"}`,
	))

	untouched := elo.GameElo{Elo: 1000}
	for _, username := range []string{"carol", "dave"} {
		got := userRatings(t, users, username)
		if got["ticTacToe"] != untouched || got["battleship"] != untouched {
			t.Errorf("%s is not in the match but got new ratings: %+v", username, got)
		}
	}

	alice, bob := userRatings(t, users, "alice"), userRatings(t, users, "bob")
	if alice["ticTacToe"] != (elo.GameElo{Elo: 1025, GamesPlayed: 1}) || bob["ticTacToe"] != (elo.GameElo{Elo: 975, GamesPlayed: 1}) {
		t.Errorf("tic tac toe ratings = %+v / %+v, want 1025 and 975 after one game", alice["ticTacToe"], bob["ticTacToe"])
	}
	if alice["battleship"] != untouched || bob["battleship"] != untouched {
		t.Errorf("the match was tic tac toe but battleship ratings changed: %+v / %+v", alice["battleship"], bob["battleship"])
	}
}

// TestHandleMatchResultWorksForAGameAddedLater covers a game the players have no rating for.
func TestHandleMatchResultWorksForAGameAddedLater(t *testing.T) {
	users := newMemoryDatabase(t, "users")
	matches := newMemoryDatabase(t, "matches")
	for _, username := range []string{"alice", "bob"} {
		_, err := users.Put(context.Background(), username, map[string]any{
			"username": username,
			"userelos": map[string]any{
				"ticTacToe": map[string]any{"elo": 1300, "gamesPlayed": 12},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := matches.Put(context.Background(), "match-1", MatchDocument{
		ID: "match-1", Game: "chess", Players: []string{"alice", "bob"}, Status: "active",
	})
	if err != nil {
		t.Fatal(err)
	}

	manager := NewManager(users, matches)
	session := &Session{ID: "match-1", Game: "chess", PlayerIDs: [2]string{"alice", "bob"}}
	manager.session[session.ID] = session
	client := &Client{manager: manager, session: session}

	client.handleMatchResult(json.RawMessage(`{"type":"chess","winner":"player2","player1":"alice","player2":"bob"}`))

	alice, bob := userRatings(t, users, "alice"), userRatings(t, users, "bob")
	if alice["chess"] != (elo.GameElo{Elo: elo.StartingElo - 25, GamesPlayed: 1}) {
		t.Errorf("alice chess = %+v", alice["chess"])
	}
	if bob["chess"] != (elo.GameElo{Elo: elo.StartingElo + 25, GamesPlayed: 1}) {
		t.Errorf("bob chess = %+v", bob["chess"])
	}
	for name, got := range map[string]map[string]elo.GameElo{"alice": alice, "bob": bob} {
		if got["ticTacToe"] != (elo.GameElo{Elo: 1300, GamesPlayed: 12}) {
			t.Errorf("%s tic tac toe rating changed: %+v", name, got["ticTacToe"])
		}
	}

	var match map[string]any
	if err := matches.Get(context.Background(), "match-1").ScanDoc(&match); err != nil {
		t.Fatalf("could not read completed match: %v", err)
	}
	if match["status"] != "finished" || match["winner"] != "player2" {
		t.Errorf("match status/winner = %v/%v, want finished/player2", match["status"], match["winner"])
	}
	if match["player1OldElo"] != float64(elo.StartingElo) || match["player2NewElo"] != float64(elo.StartingElo+25) {
		t.Errorf("match ratings = %v -> %v and %v -> %v", match["player1OldElo"], match["player1NewElo"], match["player2OldElo"], match["player2NewElo"])
	}
}
