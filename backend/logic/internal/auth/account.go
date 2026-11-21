package auth

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/go-kivik/kivik/v4"
	"golang.org/x/crypto/bcrypt"
)

// Account actions for the user who is logged in: change password and delete
// account. Both ask for the current password again, so a browser that was left
// logged in is not enough to take over or remove the account.

// DeletedUsername replaces the name of a deleted user in archived matches.
// A real username can never contain "[" (see ValidateUsername), so it cannot
// be mistaken for a user and nobody can register it.
const DeletedUsername = "[deleted]"

type changePasswordRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

type deleteAccountRequest struct {
	Password string `json:"password"`
}

// currentUser finds the session of the request and the user document that
// belongs to it. When that fails it writes the error response and returns false.
//
// The user is read as a map and not as a User, so that fields the User struct
// does not know about are kept when the document is saved again.
func (h *Handler) currentUser(w http.ResponseWriter, r *http.Request) (*Session, map[string]interface{}, bool) {
	session, err := h.GetSession(r)
	if err != nil {
		http.Error(w, "Not authenticated", http.StatusUnauthorized)
		return nil, nil, false
	}

	var user map[string]interface{}
	err = h.Db.Get(r.Context(), session.Username).ScanDoc(&user)
	if err != nil {
		http.Error(w, "User not found", http.StatusNotFound)
		return nil, nil, false
	}

	return session, user, true
}

// passwordMatches checks a password against the bcrypt hash in a user document.
func passwordMatches(user map[string]interface{}, password string) bool {
	hash, ok := user["password"].(string)
	if !ok {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// ChangePasswordHandler stores a new password for the logged-in user.
func (h *Handler) ChangePasswordHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Invalid request method", http.StatusMethodNotAllowed)
		return
	}

	session, user, ok := h.currentUser(w, r)
	if !ok {
		return
	}

	var request changePasswordRequest
	err := json.NewDecoder(r.Body).Decode(&request)
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// 403 and not 401, so the frontend can tell a wrong password from a session that has expired.
	if !passwordMatches(user, request.CurrentPassword) {
		http.Error(w, "Current password is wrong", http.StatusForbidden)
		return
	}

	// Same rule as when registering: between 8 and 20 characters
	if err := ValidatePassword(request.NewPassword); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(request.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "Failed to hash password", http.StatusInternalServerError)
		return
	}

	// The document still holds its _rev, so this updates the existing user
	user["password"] = string(hashedPassword)
	_, err = h.Db.Put(r.Context(), session.Username, user)
	if err != nil {
		log.Println("Unable to save new password: ", err)
		http.Error(w, "Could not save the new password", http.StatusInternalServerError)
		return
	}

	// The password is already changed, so a failure here is only logged
	err = h.deleteSessions(r.Context(), session.Username, session.SessionId)
	if err != nil {
		log.Println("Could not log out the other sessions: ", err)
	}

	w.WriteHeader(http.StatusNoContent)
}

// DeleteAccountHandler deletes the logged-in user: the user document with the
// ratings in it and every session. The matches the user has played are kept
// for the opponents, with the name replaced by DeletedUsername.
func (h *Handler) DeleteAccountHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "Invalid request method", http.StatusMethodNotAllowed)
		return
	}

	session, user, ok := h.currentUser(w, r)
	if !ok {
		return
	}

	var request deleteAccountRequest
	err := json.NewDecoder(r.Body).Decode(&request)
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if !passwordMatches(user, request.Password) {
		http.Error(w, "Password is wrong", http.StatusForbidden)
		return
	}

	rev, _ := user["_rev"].(string)
	_, err = h.Db.Delete(r.Context(), session.Username, rev)
	if err != nil {
		log.Println("Unable to delete user: ", err)
		http.Error(w, "Could not delete the account", http.StatusInternalServerError)
		return
	}

	// The user is gone. The rest is cleaning up, so a failure is only logged.
	_, err = h.Sessions.Delete(r.Context(), session.SessionId, session.Rev)
	if err != nil {
		log.Println("Could not delete session", err)
	}

	err = h.deleteSessions(r.Context(), session.Username, "")
	if err != nil {
		log.Println("Could not delete the other sessions: ", err)
	}

	if h.Matches != nil {
		err = anonymizeMatches(r.Context(), h.Matches, session.Username)
		if err != nil {
			log.Println("Could not remove the username from the match history: ", err)
		}
	}

	// Sletter cookie, på samme måte som ved logout
	http.SetCookie(w, &http.Cookie{
		Name:     "sessionToken",
		Value:    "",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   false,
		SameSite: http.SameSiteLaxMode,
		Path:     "/",
	})

	w.WriteHeader(http.StatusNoContent)
}

// deleteSessions deletes every session of a user, except the one with the ID
// in keep. Pass "" to delete them all.
func (h *Handler) deleteSessions(ctx context.Context, username string, keep string) error {
	rows := h.Sessions.AllDocs(ctx, kivik.IncludeDocs())
	defer rows.Close()

	for rows.Next() {
		var session Session

		err := rows.ScanDoc(&session)
		if err != nil {
			return err
		}

		if session.Username != username || session.SessionId == keep {
			continue
		}

		_, err = h.Sessions.Delete(ctx, session.SessionId, session.Rev)
		if err != nil {
			return err
		}
	}
	return rows.Err()
}

// anonymizeMatches replaces the username with DeletedUsername in every match
// in the database. The matches are kept, so the opponents keep their history.
func anonymizeMatches(ctx context.Context, matches *kivik.DB, username string) error {
	rows := matches.AllDocs(ctx, kivik.IncludeDocs())
	defer rows.Close()

	for rows.Next() {
		// A map and not a struct, so every field of the match is kept
		var match map[string]interface{}

		err := rows.ScanDoc(&match)
		if err != nil {
			return err
		}

		if !replacePlayer(match, username) {
			continue
		}

		id, _ := match["_id"].(string)
		_, err = matches.Put(ctx, id, match)
		if err != nil {
			return err
		}
	}
	return rows.Err()
}

// replacePlayer replaces username with DeletedUsername in the "players" list
// of a match document. It reports whether anything was changed.
func replacePlayer(match map[string]interface{}, username string) bool {
	players, ok := match["players"].([]interface{})
	if !ok {
		return false
	}

	changed := false
	for i, player := range players {
		if player == username {
			players[i] = DeletedUsername
			changed = true
		}
	}
	return changed
}
