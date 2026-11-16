package stats

type GameElo struct {
	Elo         int `json:"elo"`
	GamesPlayed int `json:"gamesPlayed"`
}

type PlayerDocument struct {
	ID       string             `json:"_id"`
	Username string             `json:"username"`
	UserElos map[string]GameElo `json:"userelos"`
}

// Match history
type MatchPlayer struct {
	Name string `json:"name"`
}

type MatchLogg struct {
	Game    string        `json:"game"`
	Players []MatchPlayer `json:"players"`
	Winner  string        `json:"winner"`
	Loser   string        `json:"loser"`
}

type EloList struct {
	GameName    string `json:"gameName"`
	Elo         int    `json:"elo"`
	GamesPlayed int    `json:"gamesPlayed"`
}

// API response
type StatsResponse struct {
	Winrate          float64     `json:"winrate"`
	Elo              []EloList   `json:"elo"`
	TotalGamesPlayed int         `json:"totalGamesPlayed"`
	Matchlog         []MatchLogg `json:"matchlog"`
}
