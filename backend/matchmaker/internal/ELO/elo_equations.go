package ELO

import "math"

func CalcChance(player1 int, player2 int) float64 {
	chanceToWinPlayer1 := 1.0 / (1.0 + math.Pow(10, float64(player2-player1)/400.0))
	return chanceToWinPlayer1
}

func AdjustElo(K int, expected float64, actual float64) int {
	result := K * (int(actual - expected))
	return result
}

func DecideK(gamesPlayed int) int {
	var k int

	if gamesPlayed < 10 {
		k = 50
	} else if gamesPlayed < 50 {
		k = 30
	} else {
		k = 20
	}
	return k
}
