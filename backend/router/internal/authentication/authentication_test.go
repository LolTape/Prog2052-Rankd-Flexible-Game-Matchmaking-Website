package authentication

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	kivik "github.com/go-kivik/kivik/v4"
	_ "github.com/go-kivik/kivik/v4/couchdb"

	"router/internal/consts"
	"router/internal/couchdb"
	"router/internal/couchtest"
)

// These tests run against an in-memory fake CouchDB (internal/couchtest).

func newTestAuth(t *testing.T) (*Auth, *couchtest.Fake) {
	t.Helper()
	fake := couchtest.New(t)
	client, err := kivik.New("couch", fake.URL())
	if err != nil {
		t.Fatalf("kivik.New: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	store := &couchdb.Store{
		Client:   client,
		Sessions: client.DB(consts.SessionsDB),
		Config:   client.DB(consts.ConfigDB),
		Matches:  client.DB(consts.MatchesDB),
	}
	// Built by hand instead of New so no sweep goroutine is left running.
	return &Auth{store: store, cache: map[string]cached{}}, fake
}

func putSession(fake *couchtest.Fake, id, username string, expiry time.Time) {
	fake.Put(consts.SessionsDB, id, map[string]any{
		"username": username,
		"expiryAt": expiry.Format(time.RFC3339Nano),
	})
}

// request builds a request the way an API client would send it (no HTML accept).
func request(token string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	if token != "" {
		r.AddCookie(&http.Cookie{Name: consts.SessionCookie, Value: token})
	}
	return r
}

// run sends r through Check and reports whether the wrapped handler ran, and
// which user it saw.
func run(a *Auth, r *http.Request) (rec *httptest.ResponseRecorder, called bool, user string) {
	rec = httptest.NewRecorder()
	a.Check(func(w http.ResponseWriter, r *http.Request) {
		called = true
		user, _ = UserFrom(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})(rec, r)
	return rec, called, user
}

func sessionReads(fake *couchtest.Fake, id string) int {
	return fake.Hits("GET", consts.SessionsDB, id)
}

// ---- Check ----

func TestCheckValidSessionRunsHandlerWithUser(t *testing.T) {
	a, fake := newTestAuth(t)
	putSession(fake, "tok-1", "ola", time.Now().Add(time.Hour))

	rec, called, user := run(a, request("tok-1"))
	if !called {
		t.Fatalf("handler did not run; status %d", rec.Code)
	}
	if user != "ola" {
		t.Errorf("user in context = %q, want ola", user)
	}
	if rec.Code != http.StatusNoContent {
		t.Errorf("status = %d, want the handler's 204", rec.Code)
	}
}

func TestCheckRejectsBadCredentials(t *testing.T) {
	cases := []struct {
		name string
		req  func() *http.Request
	}{
		{"no cookie", func() *http.Request { return request("") }},
		{"empty cookie", func() *http.Request {
			r := request("")
			r.Header.Set("Cookie", consts.SessionCookie+"=")
			return r
		}},
		{"unknown session", func() *http.Request { return request("does-not-exist") }},
		{"other cookie only", func() *http.Request {
			r := request("")
			r.AddCookie(&http.Cookie{Name: "somethingElse", Value: "tok-1"})
			return r
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, fake := newTestAuth(t)
			putSession(fake, "tok-1", "ola", time.Now().Add(time.Hour))

			rec, called, _ := run(a, c.req())
			if called {
				t.Fatal("handler ran for an unauthenticated request")
			}
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("status = %d, want 401", rec.Code)
			}
		})
	}
}

func TestCheckExpiredSessionIsRejectedAndDeleted(t *testing.T) {
	a, fake := newTestAuth(t)
	putSession(fake, "tok-old", "ola", time.Now().Add(-time.Minute))

	rec, called, _ := run(a, request("tok-old"))
	if called {
		t.Fatal("handler ran for an expired session")
	}
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
	if fake.Has(consts.SessionsDB, "tok-old") {
		t.Error("expired session was not deleted from the database")
	}
	if _, cached := a.cache["tok-old"]; cached {
		t.Error("expired session was put in the cache")
	}
}

func TestCheckDatabaseDownIsRejected(t *testing.T) {
	a, fake := newTestAuth(t)
	putSession(fake, "tok-1", "ola", time.Now().Add(time.Hour))
	fake.SetDown(true)

	rec, called, _ := run(a, request("tok-1"))
	if called {
		t.Fatal("handler ran although the session could not be verified")
	}
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}

	// Nothing was cached, so the user gets in once the database is back.
	fake.SetDown(false)
	if _, called, _ := run(a, request("tok-1")); !called {
		t.Error("handler did not run after the database recovered")
	}
}

// ---- cache ----

func TestSessionIsCachedAfterFirstLookup(t *testing.T) {
	a, fake := newTestAuth(t)
	putSession(fake, "tok-1", "ola", time.Now().Add(time.Hour))

	for i := 0; i < 3; i++ {
		if _, called, user := run(a, request("tok-1")); !called || user != "ola" {
			t.Fatalf("request %d: called=%v user=%q", i, called, user)
		}
	}
	if n := sessionReads(fake, "tok-1"); n != 1 {
		t.Errorf("session was read from the database %d times, want 1", n)
	}
}

// A cached session keeps working until the cache entry runs out, even if the
// session document has been deleted (e.g. by logout) in the meantime.
func TestCachedSessionOutlivesDatabaseDocument(t *testing.T) {
	a, fake := newTestAuth(t)
	putSession(fake, "tok-1", "ola", time.Now().Add(time.Hour))
	run(a, request("tok-1")) // fills the cache
	fake.Remove(consts.SessionsDB, "tok-1")

	if _, called, _ := run(a, request("tok-1")); !called {
		t.Fatal("cached session was rejected while the cache entry was still fresh")
	}

	// Once the entry has run out the database is asked again and says no.
	a.mu.Lock()
	a.cache["tok-1"] = cached{username: "ola", until: time.Now().Add(-time.Second)}
	a.mu.Unlock()

	rec, called, _ := run(a, request("tok-1"))
	if called {
		t.Fatal("handler ran for a deleted session after the cache entry ran out")
	}
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

func TestStaleCacheEntryIsRefreshedFromDatabase(t *testing.T) {
	a, fake := newTestAuth(t)
	putSession(fake, "tok-1", "ola", time.Now().Add(time.Hour))
	a.cache["tok-1"] = cached{username: "someone-else", until: time.Now().Add(-time.Second)}

	_, called, user := run(a, request("tok-1"))
	if !called {
		t.Fatal("handler did not run")
	}
	if user != "ola" {
		t.Errorf("user = %q, want ola from the database, not the stale cache entry", user)
	}
	if n := sessionReads(fake, "tok-1"); n != 1 {
		t.Errorf("session was read %d times, want 1", n)
	}
}

func TestCacheEntryLifetime(t *testing.T) {
	t.Run("long session is trusted for cacheTTL", func(t *testing.T) {
		a, fake := newTestAuth(t)
		putSession(fake, "tok-1", "ola", time.Now().Add(time.Hour))

		before := time.Now()
		run(a, request("tok-1"))
		after := time.Now()

		until := a.cache["tok-1"].until
		if until.Before(before.Add(cacheTTL)) || until.After(after.Add(cacheTTL)) {
			t.Errorf("cache entry valid until %v, want about %v from now", until.Sub(before), cacheTTL)
		}
	})

	t.Run("never trusted beyond the session's own expiry", func(t *testing.T) {
		a, fake := newTestAuth(t)
		expiry := time.Now().Add(10 * time.Second) // shorter than cacheTTL
		putSession(fake, "tok-1", "ola", expiry)

		if _, called, _ := run(a, request("tok-1")); !called {
			t.Fatal("handler did not run")
		}
		if until := a.cache["tok-1"].until; !until.Equal(expiry) {
			t.Errorf("cache entry valid until %v, want the session expiry %v", until, expiry)
		}
	})
}

// Run with -race: Check is called from many goroutines at once in production.
func TestCheckConcurrentRequests(t *testing.T) {
	a, fake := newTestAuth(t)
	putSession(fake, "tok-1", "ola", time.Now().Add(time.Hour))
	putSession(fake, "tok-2", "kari", time.Now().Add(time.Hour))

	want := map[string]string{"tok-1": "ola", "tok-2": "kari", "tok-bad": ""}
	var wg sync.WaitGroup
	for i := 0; i < 30; i++ {
		for token, wantUser := range want {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, called, user := run(a, request(token))
				if called != (wantUser != "") || user != wantUser {
					t.Errorf("%s: called=%v user=%q, want user %q", token, called, user, wantUser)
				}
			}()
		}
	}
	wg.Wait()
}

func TestNewReturnsWorkingAuth(t *testing.T) {
	_, fake := newTestAuth(t)
	client, err := kivik.New("couch", fake.URL())
	if err != nil {
		t.Fatalf("kivik.New: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	putSession(fake, "tok-1", "ola", time.Now().Add(time.Hour))

	a := New(&couchdb.Store{Client: client, Sessions: client.DB(consts.SessionsDB)})
	if _, called, user := run(a, request("tok-1")); !called || user != "ola" {
		t.Errorf("called=%v user=%q, want the handler to run as ola", called, user)
	}
}

// ---- reject ----

func TestReject(t *testing.T) {
	cases := []struct {
		name         string
		path         string
		accept       string
		upgrade      string
		wantStatus   int
		wantLocation string
	}{
		{"browser page goes to login", "/", "text/html,application/xhtml+xml", "", http.StatusSeeOther, consts.LOGIN_PAGE},
		{"browser sub page goes to login", "/lobby/index.html", "text/html", "", http.StatusSeeOther, consts.LOGIN_PAGE},
		{"api call gets 401 even from a browser", "/api/me", "text/html", "", http.StatusUnauthorized, ""},
		{"fetch without html accept gets 401", "/", "application/json", "", http.StatusUnauthorized, ""},
		{"no accept header gets 401", "/", "", "", http.StatusUnauthorized, ""},
		{"websocket gets 401", "/queue/tictactoe", "text/html", "websocket", http.StatusUnauthorized, ""},
		{"websocket header is case insensitive", "/play/m1", "text/html", "WebSocket", http.StatusUnauthorized, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, c.path, nil)
			if c.accept != "" {
				r.Header.Set("Accept", c.accept)
			}
			if c.upgrade != "" {
				r.Header.Set("Upgrade", c.upgrade)
			}
			rec := httptest.NewRecorder()

			reject(rec, r)

			if rec.Code != c.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, c.wantStatus)
			}
			if got := rec.Header().Get("Location"); got != c.wantLocation {
				t.Errorf("Location = %q, want %q", got, c.wantLocation)
			}
		})
	}
}

// ---- request context ----

func TestUserContext(t *testing.T) {
	if user, ok := UserFrom(WithUser(context.Background(), "ola")); !ok || user != "ola" {
		t.Errorf("UserFrom(WithUser(ola)) = %q, %v; want ola, true", user, ok)
	}
	if user, ok := UserFrom(context.Background()); ok || user != "" {
		t.Errorf("UserFrom(empty context) = %q, %v; want \"\", false", user, ok)
	}
	if _, ok := UserFrom(WithUser(context.Background(), "")); ok {
		t.Error("an empty username must not count as logged in")
	}
}
