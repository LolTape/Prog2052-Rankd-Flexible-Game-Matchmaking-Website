package frontpage

import (
	"log"
	"main/logic/internal/auth"
	"main/logic/internal/consts"
	"net/http"

	"github.com/go-kivik/kivik/v4"
)

type Handler struct {
	Db *kivik.DB
	Sessions *kivik.DB
	Auth 	auth.Handler
}

// Funksjon som sender brukeren basert på om session er gyldig eller ei
func (h* Handler) FrontPageHandler(w http.ResponseWriter, r *http.Request) {
	session, err := h.Auth.GetSession(r)

	// Hvis session ikke er gyldig eller ikke eksisterer, sendes brukeren til login side
	if err != nil {
		http.Redirect(w, r, consts.FRONTEND_LOGIN_PATH, http.StatusSeeOther)
		return
	}

	log.Printf("Welcome %s", session.Username)
	fileServer := http.FileServer(http.Dir("../frontend/"))
	fileServer.ServeHTTP(w, r)
	
}