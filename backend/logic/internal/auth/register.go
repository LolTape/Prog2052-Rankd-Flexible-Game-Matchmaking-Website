package auth

import (
	"context"
	"encoding/json"
	"log"
	"net/http"

	"github.com/go-kivik/kivik/v4"
	"golang.org/x/crypto/bcrypt"
)

type Handler struct {
	Db *kivik.DB
}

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

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(user.Password), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "Failed to hash password", http.StatusInternalServerError)
		return
	}

	user.Password = string(hashedPassword)
	
	// Vi setter id som username, med tanke på at alle usernames skal være unik.
	rev, err := h.Db.Put(context.TODO(), user.Username, user)
	
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		log.Println("Unable to register to database: ", err)
		return
	}

	log.Println("Inserted with revision: ", rev) // add the username and password to the database
	w.WriteHeader(http.StatusCreated)
}