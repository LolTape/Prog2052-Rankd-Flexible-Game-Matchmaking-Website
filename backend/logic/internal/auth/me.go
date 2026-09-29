package auth

import (
	"context"
	"encoding/json"
	"time"

	"net/http"
)

// Endpoint som sender informasjon om nåværende bruker (dvs. brukeren som har logget inn)
func (h* Handler) MeHandler(w http.ResponseWriter, r *http.Request) {
	sessionCookie, err := r.Cookie("sessionToken")
	if err != nil {
		http.Error(w, "Not authenticated", http.StatusUnauthorized)
		return 
	}

	var session Session
	readErr := h.Sessions.Get(context.TODO(), sessionCookie.Value).ScanDoc(&session)
	
	if readErr != nil {
		http.Error(w, "Authentication error", http.StatusUnauthorized)
		return 
	}

	if session.ExpiryAt.Before(time.Now()) {
		h.Sessions.Delete(context.TODO(), session.SessionId, session.Rev)
		http.Error(w, "Session expired, please log in again", http.StatusUnauthorized)
		return
	}
	
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(session)
	
}