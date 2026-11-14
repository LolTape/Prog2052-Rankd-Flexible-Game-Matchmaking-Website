package stats

// Player data stored in CouchDB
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

// Player information inside match history
type MatchPlayer struct {
	Name string `json:"name"`
	//TODO: currently no EloAfterMatch field yet
	//EloAfterMatch int    `json:"eloAfterMatch"`
}

// Match history
type MatchLogg struct {
	Players []MatchPlayer `json:"players"`
	Winner  string        `json:"winner"`
	Loser   string        `json:"loser"`
}

// API response
type StatsResponse struct {
	Winrate          float64     `json:"winrate"`
	EloTicTacToe     int         `json:"elo_tic_tac_toe"`
	TotalGamesPlayed int         `json:"totalGamesPlayed"`
	Matchlog         []MatchLogg `json:"matchlog"`
}
