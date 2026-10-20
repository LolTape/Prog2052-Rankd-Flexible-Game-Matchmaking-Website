package internal

import "math"

// CalcChance returnerer forventet seierssannsynlighet for player1.
func CalcChance(player1 int, player2 int) float64 {
	return 1.0 / (1.0 + math.Pow(10, float64(player2-player1)/400.0))
}

// AdjustElo returnerer Elo-endringen for én spiller.
// actual: 1.0 = seier, 0.5 = uavgjort, 0.0 = tap.
func AdjustElo(k int, expected float64, actual float64) int {
	change := float64(k) * (actual - expected)
	return int(math.Round(change))
}

// DecideK velger K-faktor basert på antall spilte kamper.
func DecideK(gamesPlayed int) int {
	switch {
	case gamesPlayed < 10:
		return 50
	case gamesPlayed < 50:
		return 30
	default:
		return 20
	}
}

// CalculateNewElo beregner ny Elo for én spiller.
func CalculateNewElo(currentElo, opponentElo int, gamesPlayed int, actual float64) (int, int) {
	expected := CalcChance(currentElo, opponentElo)
	k := DecideK(gamesPlayed)
	change := AdjustElo(k, expected, actual)

	return currentElo + change, gamesPlayed + 1
}