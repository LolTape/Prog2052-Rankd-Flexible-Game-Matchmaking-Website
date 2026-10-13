package authentication

import (
	"context"
	"encoding/json"
	"go/ast"
	"net/http"
	server "router/internal/server"
	"time"
)

var tokenCache []server.Session

// AuthCheck
/**
 * Calls the checker, if not then returns out, else return the function we want
 */
func AuthCheck(next http.HandlerFunc) http.HandlerFunc {
	// returns an anonymous function that matches handler sent inn as parameter
	return func(w http.ResponseWriter, r *http.Request) {
		// If not ok, then we jump out, currently commented out until implemented correctly
		if !checkAuth(w, r) {
			return /*Her skal vi returnere logginn siden*/
		}
		// Else, continue as normal
		next(w, r)
	}
}

// checkAuth
/**
 * Checks the authentication of request
 *
 * h Hanlder er koblingen til databasen
 */
func (h *Handler) checkAuth(w http.ResponseWriter, r *http.Request) bool {
	sessionCookie, err := r.Cookie("sessionToken")
	if err != nil {
		return false
	}

	var cached server.Session
	err = json.Unmarshal([]byte(sessionCookie.Value), &cached)

	for _, session := range tokenCache {
		if session.SessionId == cached.SessionId && session.ExpiryAt.After(time.Now()) {
			return true
		}
	}

	var session server.Session
	readErr := h.Sessions.Get(context.TODO(), sessionCookie.Value).ScanDoc(&session)

	if readErr != nil {
		return false
	}

	if session.ExpiryAt.Before(time.Now()) {
		h.Sessions.Delete(context.TODO(), session.SessionId, session.Rev)
		return false
	}

	tokenCache = append(tokenCache, cached)

	// Found, so true
	return true
}
