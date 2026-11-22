package auth

import "time"

type GameElo struct {
	Elo         int `json:"elo"`
	GamesPlayed int `json:"gamesPlayed"`
}

type User struct {
	Username string             `json:"username"`
	Password string             `json:"password"`
	UserElos map[string]GameElo `json:"userelos"` // game id -> rating
	// Friends []string
	// CurrentRank map[string]int
	// HighestRank map[string]int
	// TotalGamesPlayed map[string]int
}

type Session struct {
	Username 	string 		`json:"username"`
	ExpiryAt   	time.Time	`json:"expiryAt"`
	SessionId	string		`json:"_id"`
	Rev 		string 		`json:"_rev,omitempty"`
}	

type Profile struct {
	Username string `json:"username"`
	Elo      map[string]GameElo `json:"elo"`

}
