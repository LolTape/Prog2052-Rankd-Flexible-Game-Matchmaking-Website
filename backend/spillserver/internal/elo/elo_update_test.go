package elo

import (
	"context"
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

// storeUser adds a fixture user to the test database.
func storeUser(t *testing.T, db *kivik.DB, user authUser) {
	t.Helper()

	if _, err := db.Put(context.Background(), user.Username, user); err != nil {
		t.Fatal(err)
	}
}

// loadUser reads an updated fixture user from the database.
func loadUser(t *testing.T, db *kivik.DB, username string) authUser {
	t.Helper()

	var user authUser
	if err := db.Get(context.Background(), username).ScanDoc(&user); err != nil {
		t.Fatal(err)
	}
	return user
}

// TestUpdateMatchChangesOnlyTheSelectedGame checks both game selection and outcome scoring.
func TestUpdateMatchChangesOnlyTheSelectedGame(t *testing.T) {
	tests := []struct {
		name                string
		game                string
		winner              string
		initialTicTacToe    [2]int
		initialBattleship   [2]int
		wantTicTacToe       [2]int
		wantBattleship      [2]int
		wantTicTacToeGames  [2]int
		wantBattleshipGames [2]int
	}{
		{
			name:                "tic tac toe win",
			game:                string(GameTicTacToe),
			winner:              "player1",
			initialTicTacToe:    [2]int{1000, 1000},
			initialBattleship:   [2]int{1500, 500},
			wantTicTacToe:       [2]int{1025, 975},
			wantBattleship:      [2]int{1500, 500},
			wantTicTacToeGames:  [2]int{1, 1},
			wantBattleshipGames: [2]int{0, 0},
		},
		{
			name:                "battleship draw",
			game:                string(GameBattleship),
			winner:              "draw",
			initialTicTacToe:    [2]int{1500, 500},
			initialBattleship:   [2]int{1000, 1000},
			wantTicTacToe:       [2]int{1500, 500},
			wantBattleship:      [2]int{1000, 1000},
			wantTicTacToeGames:  [2]int{0, 0},
			wantBattleshipGames: [2]int{1, 1},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			users := newUserDatabase(t)
			storeUser(t, users, authUser{
				Username: "alice",
				UserElos: EloList{
					TicTacToe:  GameElo{Elo: test.initialTicTacToe[0]},
					Battleship: GameElo{Elo: test.initialBattleship[0]},
				},
			})
			storeUser(t, users, authUser{
				Username: "bob",
				UserElos: EloList{
					TicTacToe:  GameElo{Elo: test.initialTicTacToe[1]},
					Battleship: GameElo{Elo: test.initialBattleship[1]},
				},
			})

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

			alice := loadUser(t, users, "alice")
			bob := loadUser(t, users, "bob")
			gotTicTacToe := [2]int{alice.UserElos.TicTacToe.Elo, bob.UserElos.TicTacToe.Elo}
			if gotTicTacToe != test.wantTicTacToe {
				t.Errorf("tic tac toe Elo = (%d, %d), want (%d, %d)",
					gotTicTacToe[0], gotTicTacToe[1],
					test.wantTicTacToe[0], test.wantTicTacToe[1])
			}
			gotTicTacToeGames := [2]int{alice.UserElos.TicTacToe.GamesPlayed, bob.UserElos.TicTacToe.GamesPlayed}
			if gotTicTacToeGames != test.wantTicTacToeGames {
				t.Errorf("tic tac toe games played = (%d, %d), want (%d, %d)",
					gotTicTacToeGames[0], gotTicTacToeGames[1],
					test.wantTicTacToeGames[0], test.wantTicTacToeGames[1])
			}
			gotBattleship := [2]int{alice.UserElos.Battleship.Elo, bob.UserElos.Battleship.Elo}
			if gotBattleship != test.wantBattleship {
				t.Errorf("battleship Elo = (%d, %d), want (%d, %d)",
					gotBattleship[0], gotBattleship[1],
					test.wantBattleship[0], test.wantBattleship[1])
			}
			gotBattleshipGames := [2]int{alice.UserElos.Battleship.GamesPlayed, bob.UserElos.Battleship.GamesPlayed}
			if gotBattleshipGames != test.wantBattleshipGames {
				t.Errorf("battleship games played = (%d, %d), want (%d, %d)",
					gotBattleshipGames[0], gotBattleshipGames[1],
					test.wantBattleshipGames[0], test.wantBattleshipGames[1])
			}
		})
	}
}

// TestUpdateMatchRejectsInvalidResultsWithoutChangingUsers covers invalid game and winner values.
func TestUpdateMatchRejectsInvalidResultsWithoutChangingUsers(t *testing.T) {
	tests := []struct {
		name   string
		result MatchResult
	}{
		{
			name: "unsupported game",
			result: MatchResult{
				Type: "chess", Winner: "player1", Player1: "alice", Player2: "bob",
			},
		},
		{
			name: "unsupported winner",
			result: MatchResult{
				Type: string(GameTicTacToe), Winner: "alice", Player1: "alice", Player2: "bob",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			users := newUserDatabase(t)
			storeUser(t, users, authUser{Username: "alice", UserElos: EloList{TicTacToe: GameElo{Elo: 1000}}})
			storeUser(t, users, authUser{Username: "bob", UserElos: EloList{TicTacToe: GameElo{Elo: 1000}}})

			_, err := (&EloUpdater{Users: users}).UpdateMatch(context.Background(), test.result)
			if err == nil {
				t.Fatal("expected invalid result to be rejected")
			}
			for _, username := range []string{"alice", "bob"} {
				user := loadUser(t, users, username)
				if user.UserElos.TicTacToe.Elo != 1000 || user.UserElos.TicTacToe.GamesPlayed != 0 {
					t.Errorf("%s Elo changed after invalid result: %+v", username, user.UserElos.TicTacToe)
				}
			}
		})
	}
}

// TestUpdateMatchReturnsErrorWhenPlayerIsMissing checks lookup failures are returned to the caller.
func TestUpdateMatchReturnsErrorWhenPlayerIsMissing(t *testing.T) {
	users := newUserDatabase(t)
	storeUser(t, users, authUser{Username: "alice"})

	_, err := (&EloUpdater{Users: users}).UpdateMatch(context.Background(), MatchResult{
		Type: string(GameTicTacToe), Winner: "player1", Player1: "alice", Player2: "missing",
	})
	if err == nil {
		t.Fatal("expected missing opponent to return an error")
	}
}
