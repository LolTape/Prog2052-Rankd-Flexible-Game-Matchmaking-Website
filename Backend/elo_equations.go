package ELO

import "math"

func calcChance(player1 int, player2 int) float64 {
	chanceToWinPlayer1 := 1.0 / (1.0 + math.Pow(10, float64(player2-player1)/400.0))
	return chanceToWinPlayer1
}

func adjustElo(K int, expected float64, actual float64) int {
	result := K * (int(actual - expected))
	return result
}