package stats

// API response
type StatsResponse struct {
	GameId           string       `json:"gameId"`
	WinRate          float64      `json:"winRate"`
	TotalGamesPlayed int          `json:"totalGamesPlayed"`
	Matches          []MatchStats `json:"matches"`
}

type Match struct {
	ID            string   `json:"_id"`
	Rev           string   `json:"_rev,omitempty"`
	Game          string   `json:"game"`
	Players       []string `json:"players"`
	Winner        string   `json:"winner"`
	Status        string   `json:"status"`
	Player1NewElo *int     `json:"player1NewElo"`
	Player2NewElo *int     `json:"player2NewElo"`
	Player1OldElo *int     `json:"player1OldElo"`
	Player2OldElo *int     `json:"player2OldElo"`
}

type MatchStats struct {
	MatchID     string     `json:"matchId"`
	Opponent    string     `json:"opponent"`
	Result      string     `json:"result"`
	UserElo     *EloChange `json:"userElo,omitempty"`
	OpponentElo *EloChange `json:"opponentElo,omitempty"`
}

type EloChange struct {
	Old int `json:"old"`
	New int `json:"new"`
}
