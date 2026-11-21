package ELO

import (
	"math"
	"testing"
)

func TestCalcChance(t *testing.T) {
	tests := []struct {
		name    string
		player1 int
		player2 int
		want    float64
	}{
		{
			name:    "equal ELO",
			player1: 1000,
			player2: 1000,
			want:    0.5,
		},
		{
			name:    "player one has higher ELO",
			player1: 1200,
			player2: 1000,
			want:    0.7597469,
		},
		{
			name:    "player two has higher ELO",
			player1: 1000,
			player2: 1200,
			want:    0.2402531,
		},
		{
			name:    "large ELO difference",
			player1: 2000,
			player2: 1000,
			want:    0.9968477,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CalcChance(tt.player1, tt.player2)

			if math.Abs(got-tt.want) > 0.00001 {
				t.Errorf("CalcChance(%d, %d) = %f, want %f",
					tt.player1, tt.player2, got, tt.want)
			}
		})
	}
}

func TestAdjustElo(t *testing.T) {
	tests := []struct {
		name     string
		k        int
		expected float64
		actual   float64
		want     int
	}{
		{
			name:     "winner gets positive adjustment",
			k:        50,
			expected: 0.5,
			actual:   1.0,
			want:     0,
		},
		{
			name:     "loser gets negative adjustment",
			k:        50,
			expected: 0.5,
			actual:   0.0,
			want:     0,
		},
		{
			name:     "equal expected and actual",
			k:        30,
			expected: 0.5,
			actual:   0.5,
			want:     0,
		},
		{
			name:     "full difference",
			k:        20,
			expected: 0.0,
			actual:   1.0,
			want:     20,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := AdjustElo(tt.k, tt.expected, tt.actual)

			if got != tt.want {
				t.Errorf("AdjustElo(%d, %f, %f) = %d, want %d",
					tt.k, tt.expected, tt.actual, got, tt.want)
			}
		})
	}
}

func TestDecideK(t *testing.T) {
	tests := []struct {
		name        string
		gamesPlayed int
		want        int
	}{
		{name: "zero games", gamesPlayed: 0, want: 50},
		{name: "nine games", gamesPlayed: 9, want: 50},
		{name: "ten games", gamesPlayed: 10, want: 30},
		{name: "forty nine games", gamesPlayed: 49, want: 30},
		{name: "fifty games", gamesPlayed: 50, want: 20},
		{name: "many games", gamesPlayed: 100, want: 20},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DecideK(tt.gamesPlayed)

			if got != tt.want {
				t.Errorf("DecideK(%d) = %d, want %d",
					tt.gamesPlayed, got, tt.want)
			}
		})
	}
}
