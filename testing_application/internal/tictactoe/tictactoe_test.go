package tictactoe

import (
	"fmt"
	"testing"
)

// play lets X follow one script and O another until the game is decided. It
// returns the board and how many moves were made.
func play(t *testing.T, forX, forO Script) (Board, int) {
	t.Helper()

	var board Board
	turn := X
	moves := 0

	for !board.Over() {
		script := forX
		if turn == O {
			script = forO
		}

		cell := script.Next(board, turn)
		if !board.Free(cell) {
			t.Fatalf("%s plays cell %d, which is not free on %v", string(turn), cell, board)
		}

		board[cell] = turn
		turn = Other(turn)
		moves++
	}

	return board, moves
}

func TestScriptsEndTheWayTheirNameSays(t *testing.T) {
	tests := []struct {
		script Script
		winner byte
		moves  int
	}{
		{XWins, X, 5},
		{OWins, O, 6},
		{Draw, 0, 9},
	}

	for _, test := range tests {
		board, moves := play(t, test.script, test.script)

		if board.Winner() != test.winner {
			t.Errorf("%s: winner is %q, want %q", test.script.Name, board.Winner(), test.winner)
		}
		if moves != test.moves {
			t.Errorf("%s: took %d moves, want %d", test.script.Name, moves, test.moves)
		}
		if test.winner == 0 && !board.Full() {
			t.Errorf("%s: a draw has to fill the board", test.script.Name)
		}
	}
}

// Two programs started with different -pattern values can meet in a match.
// The game still has to end, with only legal moves.
func TestPlayersWithDifferentScriptsFinishTheGame(t *testing.T) {
	for _, forX := range Scripts {
		for _, forO := range Scripts {
			board, moves := play(t, forX, forO)

			if !board.Over() {
				t.Errorf("X %s against O %s is not decided after %d moves", forX.Name, forO.Name, moves)
			}
		}
	}
}

func TestNextTakesTheFirstFreeCellWhenThePlanIsTaken(t *testing.T) {
	// An opponent that is not a bot has taken cells of the plan of X (0, 1, 2),
	// and X has played the last one itself
	board := Board{O, O, X, 0, X, 0, 0, 0, 0}

	if cell := XWins.Next(board, X); cell != 3 {
		t.Errorf("Next = %d, want 3, the first free cell", cell)
	}

	var full Board
	for i := range full {
		full[i] = X
	}
	if cell := XWins.Next(full, O); cell != -1 {
		t.Errorf("Next on a full board = %d, want -1", cell)
	}
}

func TestWinnerFindsEveryLine(t *testing.T) {
	for _, line := range lines {
		var board Board
		for _, cell := range line {
			board[cell] = O
		}

		if board.Winner() != O {
			t.Errorf("line %v is not seen as a win", line)
		}
	}

	if winner := (Board{X, O, X, 0, O, 0, 0, 0, 0}).Winner(); winner != 0 {
		t.Errorf("a board without three in a row has winner %q", winner)
	}
}

func TestForMatchIsTheSameForBothPlayersAndUsesEveryScript(t *testing.T) {
	picked := map[string]int{}

	for i := 0; i < 300; i++ {
		// Match ids are 32 hex characters
		id := fmt.Sprintf("%032x", i*7919)

		first, second := ForMatch(id), ForMatch(id)
		if first.Name != second.Name {
			t.Fatalf("match %s gives %s and then %s", id, first.Name, second.Name)
		}
		picked[first.Name]++
	}

	for _, script := range Scripts {
		if picked[script.Name] < 50 {
			t.Errorf("%s was picked for %d of 300 matches, want about 100", script.Name, picked[script.Name])
		}
	}
}

func TestByName(t *testing.T) {
	if script, ok := ByName("draw"); !ok || script.Name != "draw" {
		t.Errorf("ByName(draw) = %v, %v", script.Name, ok)
	}
	if _, ok := ByName("mixed"); ok {
		t.Error("mixed is not a script of its own")
	}
}
