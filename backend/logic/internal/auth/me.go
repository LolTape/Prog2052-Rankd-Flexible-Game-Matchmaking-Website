package auth

import (
	"encoding/json"
	"log"
	"time"

	"net/http"
)

// Endpoint som sender informasjon om nåværende bruker (dvs. brukeren som har logget inn)
func (h* Handler) MeHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	sessionCookie, err := r.Cookie("sessionToken")
	if err != nil {
		http.Error(w, "Not authenticated", http.StatusUnauthorized)
		return 
	}

	var session Session
	readErr := h.Sessions.Get(r.Context(), sessionCookie.Value).ScanDoc(&session)
	
	if readErr != nil {
		http.Error(w, "Authentication error", http.StatusUnauthorized)
		return 
	}

	if session.ExpiryAt.Before(time.Now()) {
		h.Sessions.Delete(r.Context(), session.SessionId, session.Rev)
		http.Error(w, "Session expired, please log in again", http.StatusUnauthorized)
		return
	}

	var user User
	err = h.Db.Get(r.Context(), session.Username).ScanDoc(&user)
	if err != nil {
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}

	// Spill brukeren ikke har rating i vises med startingElo
	games, err := h.gameIDs(r.Context())
	if err != nil {
		log.Println("Unable to read the games: ", err)
	}

	profile := Profile{
		Username: user.Username,
		Elo:      withMissingGames(user.UserElos, games),
	}

	w.Header().Set("Content-Type", "application/json")

	err = json.NewEncoder(w).Encode(profile)
	if err != nil {
		log.Printf("Unable to encode profile: %v", err)
	}
	
}