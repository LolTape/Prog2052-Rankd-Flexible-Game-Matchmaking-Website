package matchmaking

import (
	"testing"

	"matchmaker/internal/model"
)

func TestCheckMatch(t *testing.T) {
	tests := []struct {
		name                 string
		elo1                 int
		elo2                 int
		acceptableDifference float64
		expected             bool
	}{
		{
			name:                 "equal ELO",
			elo1:                 1000,
			elo2:                 1000,
			acceptableDifference: 0.1,
			expected:             true,
		},
		{
			name:                 "similar ELO",
			elo1:                 1000,
			elo2:                 1050,
			acceptableDifference: 0.1,
			expected:             true,
		},
		{
			name:                 "large ELO difference",
			elo1:                 1000,
			elo2:                 2000,
			acceptableDifference: 0.1,
			expected:             false,
		},
		{
			name:                 "large difference but relaxed matching",
			elo1:                 1000,
			elo2:                 2000,
			acceptableDifference: 0.5,
			expected:             true,
		},
		{
			name:                 "zero acceptable difference with equal ELO",
			elo1:                 1000,
			elo2:                 1000,
			acceptableDifference: 0,
			expected:             true,
		},
		{
			name:                 "negative acceptable difference",
			elo1:                 1000,
			elo2:                 1000,
			acceptableDifference: -0.1,
			expected:             false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			player1 := model.QueueEntry{
				PlayerID: "player1",
				ELO:      tt.elo1,
			}

			player2 := model.QueueEntry{
				PlayerID: "player2",
				ELO:      tt.elo2,
			}

			got := CheckMatch(
				player1,
				player2,
				tt.acceptableDifference,
			)

			if got != tt.expected {
				t.Errorf(
					"CheckMatch() = %v, expected %v",
					got,
					tt.expected,
				)
			}
		})
	}
}
