// Package tictactoe has the board and the planned games that the bots in cmd/loadtest play.
package tictactoe

import "hash/fnv"

// The marks on the board. X is the first player of the match and starts.
const (
	X byte = 'X'
	O byte = 'O'
)

// Board is the nine cells, row by row. A free cell is 0.
//
//	0 1 2
//	3 4 5
//	6 7 8
type Board [9]byte

// Three in a row: the rows, the columns and the diagonals
var lines = [8][3]int{
	{0, 1, 2}, {3, 4, 5}, {6, 7, 8},
	{0, 3, 6}, {1, 4, 7}, {2, 5, 8},
	{0, 4, 8}, {2, 4, 6},
}

// Winner returns X or O when one of them has three in a row, and 0 when
// nobody has.
func (b Board) Winner() byte {
	for _, line := range lines {
		mark := b[line[0]]
		if mark != 0 && mark == b[line[1]] && mark == b[line[2]] {
			return mark
		}
	}
	return 0
}

// Full reports whether every cell is taken.
func (b Board) Full() bool {
	for _, mark := range b {
		if mark == 0 {
			return false
		}
	}
	return true
}

// Over reports whether the game is decided: somebody has won, or the board is
// full and it is a draw.
func (b Board) Over() bool {
	return b.Winner() != 0 || b.Full()
}

// Free reports whether cell is on the board and not taken.
func (b Board) Free(cell int) bool {
	return cell >= 0 && cell < len(b) && b[cell] == 0
}

// Other returns the mark of the opponent.
func Other(mark byte) byte {
	if mark == X {
		return O
	}
	return X
}

type Script struct {
	Name string
	x, o []int
}

// The three current planned games. When both players follow the same one, it ends the way its name says.
var (
	XWins = Script{Name: "xwins", x: []int{0, 1, 2}, o: []int{3, 4}}            // X takes the top row with move 5
	OWins = Script{Name: "owins", x: []int{0, 1, 3}, o: []int{2, 4, 6}}         // O takes a diagonal with move 6
	Draw  = Script{Name: "draw", x: []int{0, 2, 3, 7, 8}, o: []int{1, 4, 5, 6}} // the board fills up, move 9
)

// Scripts is every planned game.
var Scripts = []Script{XWins, OWins, Draw}

// ByName returns the planned game with that name.
func ByName(name string) (Script, bool) {
	for _, script := range Scripts {
		if script.Name == name {
			return script, true
		}
	}
	return Script{}, false
}

// ForMatch picks a planned game from the id of the match. Both players know the id, so they pick the same game without
// talking to each other. This also works when they run in two different programs.
func ForMatch(matchID string) Script {
	hash := fnv.New32a()
	hash.Write([]byte(matchID))
	return Scripts[hash.Sum32()%uint32(len(Scripts))]
}

// Next returns the cell mark plays now: the first cell of its plan that is
// free. When the plan is used up or taken, because the opponent does not
// follow the same script, it is the first free cell on the board. It returns
// -1 when the board is full.
func (s Script) Next(b Board, mark byte) int {
	plan := s.x
	if mark == O {
		plan = s.o
	}

	for _, cell := range plan {
		if b.Free(cell) {
			return cell
		}
	}

	for cell := range b {
		if b.Free(cell) {
			return cell
		}
	}

	return -1
}
