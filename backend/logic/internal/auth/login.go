package auth

import (
	"encoding/json"
	"log"
	"logic/internal/consts"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// Login funksjon som håndterer autentisering
func (h *Handler) LoginHandler(w http.ResponseWriter, r *http.Request) {
	// Hvis session er ugyldig, så redirekteres applikasjon til login side via GET request
	if r.Method == http.MethodGet {
		http.ServeFile(w, r, "../frontend/login/index.html")
		return
	}

	if r.Method != http.MethodPost {
		http.Error(w, "Invalid request method", http.StatusMethodNotAllowed)
		return
	}

	var credentials User
	err := json.NewDecoder(r.Body).Decode(&credentials)
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	credentials.Username = strings.TrimSpace(credentials.Username)
	if credentials.Username == "" {
		http.Error(w, "Username is required", http.StatusBadRequest)
		return
	}

	var user User
	err = h.Db.Get(r.Context(), credentials.Username).ScanDoc(&user)
	if err != nil {
		http.Error(w, "Invalid authentication error", http.StatusNotAcceptable)
		return
	}

	// Sjekker om passordet matcher med den lagrede bcrypt-hashen
	err = bcrypt.CompareHashAndPassword(
		[]byte(user.Password),
		[]byte(credentials.Password),
	)

	if err != nil {
		http.Error(w, "Invalid username or password", http.StatusUnauthorized)
		return
	}
	var newSession Session

	newSession.Username = user.Username
	// Generere tokens id
	newSession.SessionId = uuid.NewString()
	newSession.ExpiryAt = time.Now().UTC().Add(2 * time.Hour)

	_, err = h.Sessions.Put(r.Context(), newSession.SessionId, newSession)
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		log.Println("Unable to register to database: ", err)
		return
	}

	// Lager og sender cookie til browseren
	http.SetCookie(w, &http.Cookie{
		Name:     "sessionToken",
		Value:    newSession.SessionId,
		Expires:  newSession.ExpiryAt,
		HttpOnly: true,
		Secure:   false,
		SameSite: http.SameSiteLaxMode,
		Path:     consts.DEFAULT_PATH,
	})

	w.WriteHeader(http.StatusOK)

	log.Println("Login successful")
}
