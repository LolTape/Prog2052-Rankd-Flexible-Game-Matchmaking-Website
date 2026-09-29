package auth

import (
	"context"
	"fmt"
	"log"

	"net/http"
	"time"

	"github.com/go-kivik/kivik/v4"
)

// Henter SessionToken fra browseren og sjekker om det stemmer med DB
func (h *Handler) GetSession(r *http.Request) (*Session, error) {
	cookie, err := r.Cookie("sessionToken")
	if err != nil {
		log.Println("Could not find session token")
		http.FileServer(http.Dir("../../../../frontend/login/"))
		return nil, err
	}

	
	var session Session
	// Sjekk om session sin id stemmer med DB, hvis ja, sett det inn i session variabel
	err = h.Sessions.Get(r.Context(), cookie.Value).ScanDoc(&session)
	if err != nil {
		log.Println("Could not read session cookie, invalid id")
		return nil, err
	}

	// Sjekker om session cookie er expired eller ei
	if time.Now().After(session.ExpiryAt) {
		_, err = h.Sessions.Delete(
			r.Context(),
			session.SessionId,
			session.Rev,
		)
		if err != nil {
			log.Println("Could not delete expired session: ", err)
		}
		return nil, fmt.Errorf("session expired")
	}

	return &session, nil
}

// Sletter alle expired sessions
func (h *Handler) DeleteExpiredSessions(ctx context.Context) error {
	rows := h.Sessions.AllDocs(ctx, kivik.IncludeDocs())
	defer rows.Close()

	// Gå gjennom de hentet sessions og slett de som er expired
	for rows.Next() {
		var session Session

		err := rows.ScanDoc(&session)
		if err != nil {
			log.Println("Error scanning session")
			return err
		}

		if time.Now().After(session.ExpiryAt) {
			_, err := h.Sessions.Delete(ctx, session.SessionId, session.Rev)
			if err != nil {
				log.Println("Error deleting session")
				return err
			}
			log.Println("Deleted expired session: ", session.SessionId)
		}
	}
	return rows.Err()
}

// Setter hvor ofte programmet skal slette sessions
func (h *Handler) StartSessionCleanup(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	// Vi bruker select siden vi skal bruke goroutine, for den sjekker
	// om channels (ticker.C) er klar til å hente eller sende data
	for {
		select {
		case <-ticker.C:
			err := h.DeleteExpiredSessions(ctx)
			if err != nil {
				log.Println("Session cleanup: ", err)
			}
		case <-ctx.Done():
			return
		}
	}
}