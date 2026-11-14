package stats

type PlayerDocument struct {
	ID       string `json:"_id"`
	Username string `json:"username"`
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

// Match history
type MatchLogg struct {
	ID      string   `json:"_id"`
	Rev     string   `json:"_rev"`
	Game    string   `json:"game"`
	Players []string `json:"players"`
	Status  string   `json:"status"`
	Server  string   `json:"server"`
	Winner  string   `json:"winner"`
}

// API response
type StatsResponse struct {
	Winrate          float64     `json:"winrate"`
	EloTicTacToe     int         `json:"elo_tic_tac_toe"`
	TotalGamesPlayed int         `json:"totalGamesPlayed"`
	Matchlog         []MatchLogg `json:"matchlog"`
}
