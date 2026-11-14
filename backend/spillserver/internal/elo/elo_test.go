package elo

import (
	"math"
	"testing"
)

// TestCalcChanceIsSymmetricAndFavorsHigherRating checks equal, higher, and lower rating expectations.
func TestCalcChanceIsSymmetricAndFavorsHigherRating(t *testing.T) {
	tests := []struct {
		name          string
		player1       int
		player2       int
		want          float64
		approximately bool
	}{
		{name: "equal ratings", player1: 1000, player2: 1000, want: 0.5},
		{name: "one rating level higher", player1: 1400, player2: 1000, want: 10.0 / 11.0, approximately: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := CalcChance(test.player1, test.player2)
			if test.approximately {
				if math.Abs(got-test.want) > 1e-12 {
					t.Errorf("CalcChance(%d, %d) = %.12f, want %.12f", test.player1, test.player2, got, test.want)
				}
			} else if got != test.want {
				t.Errorf("CalcChance(%d, %d) = %v, want %v", test.player1, test.player2, got, test.want)
			}

			otherChance := CalcChance(test.player2, test.player1)
			if math.Abs(got+otherChance-1) > 1e-12 {
				t.Errorf("opposite expected scores sum to %v, want 1", got+otherChance)
			}
		})
	}
}

// TestAdjustEloHandlesWinDrawAndLoss verifies the score-to-rating-change mapping.
func TestAdjustEloHandlesWinDrawAndLoss(t *testing.T) {
	tests := []struct {
		name       string
		actual     float64
		wantChange int
	}{
		{name: "win", actual: 1, wantChange: 25},
		{name: "draw", actual: 0.5, wantChange: 0},
		{name: "loss", actual: 0, wantChange: -25},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := AdjustElo(50, 0.5, test.actual); got != test.wantChange {
				t.Errorf("AdjustElo() = %d, want %d", got, test.wantChange)
			}
		})
	}
}

// TestDecideKUsesExpectedGameCountBoundaries covers each K-factor transition.
func TestDecideKUsesExpectedGameCountBoundaries(t *testing.T) {
	tests := []struct {
		gamesPlayed int
		want        int
	}{
		{gamesPlayed: 0, want: 50},
		{gamesPlayed: 9, want: 50},
		{gamesPlayed: 10, want: 30},
		{gamesPlayed: 49, want: 30},
		{gamesPlayed: 50, want: 20},
	}

	for _, test := range tests {
		if got := DecideK(test.gamesPlayed); got != test.want {
			t.Errorf("DecideK(%d) = %d, want %d", test.gamesPlayed, got, test.want)
		}
	}
}

// TestCalculateNewEloIncrementsGamesAndAppliesExpectedChange checks rating and game-count updates.
func TestCalculateNewEloIncrementsGamesAndAppliesExpectedChange(t *testing.T) {
	tests := []struct {
		name       string
		actual     float64
		wantRating int
	}{
		{name: "win", actual: 1, wantRating: 1025},
		{name: "draw", actual: 0.5, wantRating: 1000},
		{name: "loss", actual: 0, wantRating: 975},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rating, games := CalculateNewElo(1000, 1000, 0, test.actual)
			if rating != test.wantRating || games != 1 {
				t.Errorf("CalculateNewElo() = (%d, %d), want (%d, 1)", rating, games, test.wantRating)
			}
		})
	}
}
