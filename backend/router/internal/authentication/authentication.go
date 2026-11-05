package authentication

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"router/internal/consts"
	"router/internal/couchdb"
)

// How long a validated session is trusted without asking CouchDB again.
const cacheTTL = 1 * time.Minute

// Auth validates the sessionToken cookie. Tokens are created by the business logic server
type Auth struct {
	store *couchdb.Store

	mu    sync.Mutex
	cache map[string]cached // session id -> cached entry
}

type cached struct {
	username string
	until    time.Time // Time to live
}

func New(store *couchdb.Store) *Auth {
	a := &Auth{store: store, cache: map[string]cached{}}
	go a.sweep()
	return a
}

// Check wraps a handler so the handler only runs for logged-in users.
func (a *Auth) Check(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		username, ok := a.authenticate(r)
		if !ok {
			reject(w, r)
			return
		}
		next(w, r.WithContext(WithUser(r.Context(), username)))
	}
}

// authenticate returns the username for a valid session cookie.
func (a *Auth) authenticate(r *http.Request) (string, bool) {
	cookie, err := r.Cookie(consts.SessionCookie)
	if err != nil || cookie.Value == "" {
		return "", false
	}
	id := cookie.Value // the cookie value is the session _id (a UUID)

	// Important that we lock the cache, that way we dont find something that may be edited on at the same time (run conditions)
	a.mu.Lock()
	c, hit := a.cache[id]
	a.mu.Unlock()
	if hit && time.Now().Before(c.until) {
		return c.username, true
	}

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	// If not cached or cache expired, check db
	sess, err := a.store.GetSession(ctx, id)
	if err != nil {
		if !errors.Is(err, couchdb.ErrNotFound) {
			log.Printf("auth: session lookup failed: %v", err)
		}
		return "", false
	}

	// If exist but expired
	if time.Now().After(sess.ExpiryAt) {
		if err := a.store.DeleteSession(ctx, sess.SessionId, sess.Rev); err != nil {
			log.Printf("auth: delete expired session: %v", err)
		}
		return "", false
	}

	// Exist and not expired, put in cache
	until := time.Now().Add(cacheTTL)
	if sess.ExpiryAt.Before(until) {
		until = sess.ExpiryAt
	}
	a.mu.Lock()
	a.cache[id] = cached{username: sess.Username, until: until}
	a.mu.Unlock()

	// Return the user and true to continue
	return sess.Username, true
}

// reject sends a browser to the login page and gives API/WebSocket callers a 401.
func reject(w http.ResponseWriter, r *http.Request) {
	isUpgrade := strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
	wantsHTML := strings.Contains(r.Header.Get("Accept"), "text/html")

	if wantsHTML && !isUpgrade && !strings.HasPrefix(r.URL.Path, consts.API_PATH) {
		http.Redirect(w, r, consts.LOGIN_PAGE, http.StatusSeeOther)
		return
	}
	http.Error(w, "unauthorized", http.StatusUnauthorized)
}

// sweep drops expired cache entries, its important that we lock this, or else someone may try to use/change something at the same time
func (a *Auth) sweep() {
	for range time.Tick(5 * time.Minute) {
		now := time.Now()
		a.mu.Lock()
		for id, c := range a.cache {
			if now.After(c.until) {
				delete(a.cache, id)
			}
		}
		a.mu.Unlock()
	}
}

// ---- request context ----

type userKey struct{}

func WithUser(ctx context.Context, username string) context.Context {
	return context.WithValue(ctx, userKey{}, username)
}

// UserFrom returns the logged-in username set by Check.
func UserFrom(ctx context.Context) (string, bool) {
	u, ok := ctx.Value(userKey{}).(string)
	return u, ok && u != ""
}
