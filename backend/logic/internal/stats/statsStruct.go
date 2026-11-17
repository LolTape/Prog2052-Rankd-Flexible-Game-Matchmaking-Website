package stats


// API response
type StatsResponse struct {
	GameId           string      `json:"gameId"`
	WinRate          float64     `json:"winRate"`
	TotalGamesPlayed int         `json:"totalGamesPlayed"`
	Matches         []MatchStats `json:"matches"`
}

type Match struct {
	ID      string        `json:"_id"`
	Rev 	string 		  `json:"_rev,omitempty"`
	Game    string        `json:"game"`
	Players []string      `json:"players"`
	Winner  string        `json:"winner"`
	Status  string         `json:"status"`
}

type MatchStats struct {
	MatchID   string    `json:"matchId"`
	Opponent string 	  `json:"opponent"`
	Result  string        `json:"result"`
	
}