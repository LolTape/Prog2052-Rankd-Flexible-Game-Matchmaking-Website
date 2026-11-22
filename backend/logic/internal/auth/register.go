package auth

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"

	"github.com/go-kivik/kivik/v4"
	"golang.org/x/crypto/bcrypt"
)

type Handler struct {
	Db       *kivik.DB
	Sessions *kivik.DB
	// The archived matches. Only used when an account is deleted, to take the
	// username out of the match history. May be nil.
	Matches *kivik.DB
	// The games, to know which ratings a user should have. May be nil.
	Games *kivik.DB
}

// Funksjonen for å registrere brukere.
func (h *Handler) RegisterHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Invalid request method", http.StatusMethodNotAllowed)
		return
	}

	var user User
	err := json.NewDecoder(r.Body).Decode(&user)
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		log.Println("Unable to decode: ", err)
		return
	}

	user.Username = strings.TrimSpace(user.Username)
	if user.Username == "" {
		http.Error(w, "Username is required", http.StatusBadRequest)
		return
	}

	// Avviser brukernavn med tegn som kan brukes til script-injeksjon
	if err := ValidateUsername(user.Username); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Passordet må være mellom 8 og 20 tegn
	if err := ValidatePassword(user.Password); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Hasher passord med bruk av bcrypt
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(user.Password), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "Failed to hash password", http.StatusInternalServerError)
		return
	}

	user.Password = string(hashedPassword)

	// Startrating i alle spillene som ligger i games-databasen
	games, err := h.gameIDs(r.Context())
	if err != nil {
		log.Println("Unable to read the games, registering without ratings: ", err)
	}
	user.UserElos = startingRatings(games)

	// Vi setter id som username, med tanke på at alle usernames skal være unik.
	rev, err := h.Db.Put(context.TODO(), user.Username, user)

	if err != nil {
		if kivik.HTTPStatus(err) == http.StatusConflict {
			http.Error(w, "Username already exists", http.StatusBadRequest)
			return
		}
		log.Println("Unable to register to database: ", err)
		http.Error(w, "Invalid request body", http.StatusInternalServerError)
		return
	}

	log.Println("Inserted with revision: ", rev)
	w.WriteHeader(http.StatusCreated)
}
