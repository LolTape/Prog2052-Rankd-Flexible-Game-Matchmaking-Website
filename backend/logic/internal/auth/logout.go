package auth

import (
	"log"
	"main/logic/internal/consts"
	"net/http"
	"time"
)

// Funksjon som håndterer logout for brukeren
func (h *Handler) LogoutHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Invalid request method", http.StatusMethodNotAllowed)
		return
	}

	// Henter cookie, om den ikke eksisterer så sendes brukeren til login side
	cookie, err := r.Cookie("sessionToken")
	if err != nil {
		http.Redirect(w, r, consts.FRONTEND_LOGIN_PATH, http.StatusSeeOther)
		return
	}

	var session Session
	err = h.Sessions.Get(r.Context(), cookie.Value).ScanDoc(&session)
	if err == nil {
		_, err = h.Sessions.Delete(r.Context(), cookie.Value, session.Rev)
		if err != nil {
			log.Println("Could not delete session", err)
		}
	}

	// Sletter cookie
	http.SetCookie(w, &http.Cookie{
		Name: "sessionToken",
		Value: "",
		Expires: time.Unix(0,0),
		MaxAge: -1,
		HttpOnly: true,
		Secure: false,
		SameSite: http.SameSiteLaxMode,
		Path: "/",
	})

	http.Redirect(w, r, consts.FRONTEND_LOGIN_PATH, http.StatusSeeOther)
}