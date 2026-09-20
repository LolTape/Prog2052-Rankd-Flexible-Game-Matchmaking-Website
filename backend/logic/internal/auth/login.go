package auth

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)


func (h* Handler) LoginHandler(w http.ResponseWriter, r *http.Request) {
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

	var user User
	err = h.Db.Get(context.TODO(), credentials.Username).ScanDoc(&user)
	if err != nil {
		http.Error(w, "Invalid authentication error", http.StatusNotAcceptable)
		return
	}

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
	// Generere tokens via Google sin bibliotek
	newSession.SessionId = uuid.NewString()
	newSession.ExpiryAt = time.Now().Add(120 * time.Second)

	// Sender cookie til browseren
	http.SetCookie(w, &http.Cookie{
		Name: "sessionToken",
		Value: newSession.SessionId,
		Expires: newSession.ExpiryAt,
	})

	rev, err := h.Sessions.Put(context.TODO(), newSession.SessionId, newSession)
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		log.Println("Unable to register to database: ", err)
		return
	}

	log.Println("Inserted with revision: ", rev) 
	
	w.WriteHeader(http.StatusOK)

	log.Println("Login successful")
}