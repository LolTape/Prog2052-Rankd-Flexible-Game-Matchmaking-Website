package websocket

import (
	"context"
	"encoding/json"
	"testing"

	"spillserver/internal/elo"
)

// TestHandleMatchResultClaimsSessionBeforeRejectingInvalidResults documents that a received result claims the session before validation.
func TestHandleMatchResultClaimsSessionBeforeRejectingInvalidResults(t *testing.T) {
	tests := []struct {
		name    string
		payload json.RawMessage
	}{
		{name: "invalid JSON", payload: json.RawMessage(`{"type":`)},
		{name: "unsupported game", payload: json.RawMessage(`{"type":"chess","winner":"player1","player1":"alice","player2":"bob"}`)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			manager := NewManager(nil, nil)
			session := &Session{ID: "match-1"}
			manager.session[session.ID] = session
			client := &Client{manager: manager, session: session}

			client.handleMatchResult(test.payload)

			if !session.Finished {
				t.Error("received result did not claim the session before validation")
			}
			if manager.session[session.ID] != session {
				t.Error("rejected result unexpectedly removed the session")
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
		Game:    string(elo.GameTicTacToe),
		Players: []string{"alice", "bob"},
		Status:  "active",
	})
	if err != nil {
		t.Fatal(err)
	}

	manager := NewManager(users, matches)
	session := &Session{
		ID:        "match-1",
		Game:      string(elo.GameTicTacToe),
		PlayerIDs: [2]string{"alice", "bob"},
	}
	manager.session[session.ID] = session
	client := &Client{manager: manager, session: session}
	resultData, err := json.Marshal(elo.MatchResult{
		Type:    string(elo.GameTicTacToe),
		Winner:  "player1",
		Player1: "alice",
		Player2: "bob",
	})
	if err != nil {
		t.Fatal(err)
	}
	result := json.RawMessage(resultData)

	client.handleMatchResult(result)
	client.handleMatchResult(json.RawMessage(`{"type":"` + string(elo.GameTicTacToe) + `","winner":"player2","player1":"alice","player2":"bob"}`))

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
