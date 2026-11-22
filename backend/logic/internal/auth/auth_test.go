package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"logic/internal/consts"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-kivik/kivik/v4"
	_ "github.com/go-kivik/kivik/v4/couchdb"
	"github.com/go-kivik/kivik/v4/driver"
	"github.com/go-kivik/kivik/v4/mockdb"
	_ "github.com/go-kivik/kivik/v4/x/memorydb"
	"golang.org/x/crypto/bcrypt"
)

// newMemoryHandler gives each handler test isolated user and session databases.
func newMemoryHandler(t *testing.T) *Handler {
	t.Helper()

	client, err := kivik.New("memory", "")
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"users", "sessions"} {
		if err := client.CreateDB(context.Background(), name); err != nil {
			t.Fatal(err)
		}
	}

	games, _ := newGamesDatabase(t, testGames...)

	return &Handler{
		Db:       client.DB("users"),
		Sessions: client.DB("sessions"),
		Games:    games,
	}
}

var testGames = []string{"ticTacToe", "battleship"}

// fakeGames is a stand-in CouchDB that only lists the games.
type fakeGames struct {
	mu  sync.Mutex
	ids []string
}

func (f *fakeGames) add(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ids = append(f.ids, id)
}

func (f *fakeGames) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")

	if r.URL.Path != "/games/_all_docs" {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"not_found","reason":"missing"}`))
		return
	}

	type row struct {
		ID    string            `json:"id"`
		Key   string            `json:"key"`
		Value map[string]string `json:"value"`
	}
	rows := []row{{ID: "_design/views", Key: "_design/views", Value: map[string]string{"rev": "1-a"}}}
	for _, id := range f.ids {
		rows = append(rows, row{ID: id, Key: id, Value: map[string]string{"rev": "1-a"}})
	}

	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"total_rows": len(rows),
		"offset":     0,
		"rows":       rows,
	})
}

// newGamesDatabase starts a fake CouchDB with the given games.
func newGamesDatabase(t *testing.T, ids ...string) (*kivik.DB, *fakeGames) {
	t.Helper()

	fake := &fakeGames{ids: append([]string(nil), ids...)}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)

	client, err := kivik.New("couch", server.URL)
	if err != nil {
		t.Fatalf("failed to create CouchDB client: %v", err)
	}

	return client.DB("games"), fake
}

// putSession stores a session fixture using the same document ID as its cookie.
func putSession(t *testing.T, db *kivik.DB, session Session) {
	t.Helper()

	if _, err := db.Put(context.Background(), session.SessionId, session); err != nil {
		t.Fatal(err)
	}
}

// TestRegisterHandlerCreatesHashedUserWithStartingElos checks the persisted
// account defaults and duplicate handling.
func TestRegisterHandlerCreatesHashedUserWithStartingElos(t *testing.T) {
	handler := newMemoryHandler(t)
	request := httptest.NewRequest(http.MethodPost, consts.REGISTER_PATH,
		strings.NewReader(`{"username":"  alice  ","password":"secret123"}`))
	response := httptest.NewRecorder()

	handler.RegisterHandler(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("expected status %d, got %d: %s", http.StatusCreated, response.Code, response.Body)
	}

	var user User
	if err := handler.Db.Get(context.Background(), "alice").ScanDoc(&user); err != nil {
		t.Fatalf("could not read registered user: %v", err)
	}
	if user.Username != "alice" {
		t.Errorf("expected trimmed username %q, got %q", "alice", user.Username)
	}
	if user.Password == "secret123" {
		t.Fatal("password was stored in plaintext")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte("secret123")); err != nil {
		t.Errorf("stored password hash does not match submitted password: %v", err)
	}
	// One rating for every game in the games database, and nothing else
	if len(user.UserElos) != len(testGames) {
		t.Errorf("user has ratings for %d games, want %d: %+v", len(user.UserElos), len(testGames), user.UserElos)
	}
	for _, name := range testGames {
		elo, ok := user.UserElos[name]
		if !ok {
			t.Errorf("%s is in the games database but the user got no rating for it", name)
			continue
		}
		if elo.Elo != startingElo || elo.GamesPlayed != 0 {
			t.Errorf("%s starting stats = %+v, want Elo %d and 0 games", name, elo, startingElo)
		}
	}

	response = httptest.NewRecorder()
	handler.RegisterHandler(response, httptest.NewRequest(http.MethodPost, consts.REGISTER_PATH,
		strings.NewReader(`{"username":"alice","password":"another123"}`)))
	if response.Code != http.StatusBadRequest {
		t.Errorf("expected duplicate username status %d, got %d", http.StatusBadRequest, response.Code)
	}
}

// TestRegisterHandlerRejectsInvalidRequests checks method, JSON, and username validation.
func TestRegisterHandlerRejectsInvalidRequests(t *testing.T) {
	tests := []struct {
		name   string
		method string
		body   string
		want   int
	}{
		{name: "unsupported method", method: http.MethodGet, body: `{}`, want: http.StatusMethodNotAllowed},
		{name: "invalid JSON", method: http.MethodPost, body: `{`, want: http.StatusBadRequest},
		{name: "blank username", method: http.MethodPost, body: `{"username":"  ","password":"secret123"}`, want: http.StatusBadRequest},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := newMemoryHandler(t)
			response := httptest.NewRecorder()
			handler.RegisterHandler(response, httptest.NewRequest(test.method, consts.REGISTER_PATH, strings.NewReader(test.body)))
			if response.Code != test.want {
				t.Errorf("status = %d, want %d", response.Code, test.want)
			}
		})
	}
}

// TestLoginHandlerCreatesSessionAndCookie checks that successful
// login persists a session and sets its cookie.
func TestLoginHandlerCreatesSessionAndCookie(t *testing.T) {
	handler := newMemoryHandler(t)
	hash, err := bcrypt.GenerateFromPassword([]byte("secret123"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := handler.Db.Put(context.Background(), "alice", User{Username: "alice", Password: string(hash)}); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	request := httptest.NewRequest(http.MethodPost, consts.LOGIN_PATH,
		strings.NewReader(`{"username":" alice ","password":"secret123"}`))
	response := httptest.NewRecorder()
	handler.LoginHandler(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, response.Code, response.Body)
	}
	cookies := response.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected one session cookie, got %d", len(cookies))
	}
	cookie := cookies[0]
	if cookie.Name != "sessionToken" || cookie.Value == "" {
		t.Fatalf("unexpected session cookie: %+v", cookie)
	}
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" {
		t.Errorf("unexpected session cookie attributes: %+v", cookie)
	}
	if cookie.Expires.Before(start.Add(119*time.Minute)) || cookie.Expires.After(start.Add(121*time.Minute)) {
		t.Errorf("session cookie expiry = %v, want approximately two hours after login", cookie.Expires)
	}

	var session Session
	if err := handler.Sessions.Get(context.Background(), cookie.Value).ScanDoc(&session); err != nil {
		t.Fatalf("could not read persisted session: %v", err)
	}
	if session.Username != "alice" || session.SessionId != cookie.Value {
		t.Errorf("persisted session = %+v, want alice and cookie session ID", session)
	}
	if session.ExpiryAt.Before(start.Add(119*time.Minute)) || session.ExpiryAt.After(start.Add(121*time.Minute)) {
		t.Errorf("persisted session expiry = %v, want approximately two hours after login", session.ExpiryAt)
	}
}

// TestLoginHandlerRejectsInvalidRequestsAndCredentials ensures failed
// logins do not issue cookies.
func TestLoginHandlerRejectsInvalidRequestsAndCredentials(t *testing.T) {
	handler := newMemoryHandler(t)
	hash, err := bcrypt.GenerateFromPassword([]byte("secret123"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := handler.Db.Put(context.Background(), "alice", User{Username: "alice", Password: string(hash)}); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		method string
		body   string
		want   int
	}{
		{name: "unsupported method", method: http.MethodPut, body: `{}`, want: http.StatusMethodNotAllowed},
		{name: "invalid JSON", method: http.MethodPost, body: `{`, want: http.StatusBadRequest},
		{name: "blank username", method: http.MethodPost, body: `{"username":" ","password":"secret123"}`, want: http.StatusBadRequest},
		{name: "unknown username", method: http.MethodPost, body: `{"username":"missing","password":"secret123"}`, want: http.StatusNotAcceptable},
		{name: "wrong password", method: http.MethodPost, body: `{"username":"alice","password":"wrong"}`, want: http.StatusUnauthorized},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.LoginHandler(response, httptest.NewRequest(test.method, consts.LOGIN_PATH, strings.NewReader(test.body)))
			if response.Code != test.want {
				t.Errorf("status = %d, want %d", response.Code, test.want)
			}
			if len(response.Result().Cookies()) != 0 {
				t.Error("invalid login unexpectedly set a cookie")
			}
		})
	}
}

// TestGetSessionHandlesMissingValidAndExpiredSessions checks cookie
// lookup and expired-session deletion.
func TestGetSessionHandlesMissingValidAndExpiredSessions(t *testing.T) {
	handler := newMemoryHandler(t)

	if _, err := handler.GetSession(httptest.NewRequest(http.MethodGet, "/", nil)); err == nil {
		t.Fatal("expected missing cookie to be rejected")
	}

	valid := Session{
		Username:  "alice",
		SessionId: "valid-session",
		ExpiryAt:  time.Now().Add(time.Hour),
	}
	putSession(t, handler.Sessions, valid)
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.AddCookie(&http.Cookie{Name: "sessionToken", Value: valid.SessionId})
	got, err := handler.GetSession(request)
	if err != nil {
		t.Fatalf("valid session was rejected: %v", err)
	}
	if got.Username != valid.Username || got.SessionId != valid.SessionId {
		t.Errorf("session = %+v, want %+v", got, valid)
	}

	expired := Session{
		Username:  "alice",
		SessionId: "expired-session",
		ExpiryAt:  time.Now().Add(-time.Hour),
	}
	putSession(t, handler.Sessions, expired)
	request = httptest.NewRequest(http.MethodGet, "/", nil)
	request.AddCookie(&http.Cookie{Name: "sessionToken", Value: expired.SessionId})
	if _, err := handler.GetSession(request); err == nil {
		t.Fatal("expected expired session to be rejected")
	}
	if err := handler.Sessions.Get(context.Background(), expired.SessionId).Err(); err == nil {
		t.Error("expired session was not deleted")
	}
}

// TestMeHandlerReturnsCurrentProfile checks the authenticated profile response.
func TestMeHandlerReturnsCurrentProfile(t *testing.T) {
	handler := newMemoryHandler(t)
	if _, err := handler.Db.Put(context.Background(), "alice", User{Username: "alice"}); err != nil {
		t.Fatal(err)
	}
	session := Session{Username: "alice", SessionId: "session-id", ExpiryAt: time.Now().Add(time.Hour)}
	putSession(t, handler.Sessions, session)

	request := httptest.NewRequest(http.MethodGet, consts.ME_PATH, nil)
	request.AddCookie(&http.Cookie{Name: "sessionToken", Value: session.SessionId})
	response := httptest.NewRecorder()
	handler.MeHandler(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, response.Code, response.Body)
	}
	if got := response.Header().Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	var profile Profile
	if err := json.NewDecoder(response.Body).Decode(&profile); err != nil {
		t.Fatalf("could not decode profile: %v", err)
	}
	if profile.Username != "alice" {
		t.Errorf("profile username = %q, want alice", profile.Username)
	}
}

// TestMeHandlerRejectsUnauthenticatedRequests covers invalid sessions and
// sessions without a matching user.
func TestMeHandlerRejectsUnauthenticatedRequests(t *testing.T) {
	handler := newMemoryHandler(t)
	expired := Session{Username: "alice", SessionId: "expired", ExpiryAt: time.Now().Add(-time.Hour)}
	putSession(t, handler.Sessions, expired)
	orphaned := Session{Username: "missing-user", SessionId: "orphaned", ExpiryAt: time.Now().Add(time.Hour)}
	putSession(t, handler.Sessions, orphaned)

	tests := []struct {
		name   string
		method string
		cookie *http.Cookie
		want   int
	}{
		{name: "wrong method", method: http.MethodPost, want: http.StatusMethodNotAllowed},
		{name: "missing cookie", method: http.MethodGet, want: http.StatusUnauthorized},
		{name: "unknown session", method: http.MethodGet, cookie: &http.Cookie{Name: "sessionToken", Value: "missing"}, want: http.StatusUnauthorized},
		{name: "expired session", method: http.MethodGet, cookie: &http.Cookie{Name: "sessionToken", Value: expired.SessionId}, want: http.StatusUnauthorized},
		{name: "missing user", method: http.MethodGet, cookie: &http.Cookie{Name: "sessionToken", Value: orphaned.SessionId}, want: http.StatusNotFound},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, consts.ME_PATH, nil)
			if test.cookie != nil {
				request.AddCookie(test.cookie)
			}
			response := httptest.NewRecorder()
			handler.MeHandler(response, request)
			if response.Code != test.want {
				t.Errorf("status = %d, want %d", response.Code, test.want)
			}
		})
	}
}

// TestLogoutHandlerDeletesSessionAndClearsCookie checks both sides of session invalidation.
func TestLogoutHandlerDeletesSessionAndClearsCookie(t *testing.T) {
	handler := newMemoryHandler(t)
	session := Session{Username: "alice", SessionId: "session-id", ExpiryAt: time.Now().Add(time.Hour)}
	putSession(t, handler.Sessions, session)

	request := httptest.NewRequest(http.MethodPost, consts.LOGOUT_PATH, nil)
	request.AddCookie(&http.Cookie{Name: "sessionToken", Value: session.SessionId})
	response := httptest.NewRecorder()
	handler.LogoutHandler(response, request)

	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/login" {
		t.Errorf("logout response = %d, Location %q; want redirect to /login", response.Code, response.Header().Get("Location"))
	}
	cookies := response.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "sessionToken" || cookies[0].MaxAge >= 0 {
		t.Errorf("logout did not clear the session cookie: %+v", cookies)
	}
	if err := handler.Sessions.Get(context.Background(), session.SessionId).Err(); err == nil {
		t.Error("logout did not delete the persisted session")
	}
}

// TestLogoutHandlerRejectsMethodAndRedirectsWithoutCookie checks logout's
// method and missing-cookie behavior.
func TestLogoutHandlerRejectsMethodAndRedirectsWithoutCookie(t *testing.T) {
	handler := newMemoryHandler(t)

	response := httptest.NewRecorder()
	handler.LogoutHandler(response, httptest.NewRequest(http.MethodGet, consts.LOGOUT_PATH, nil))
	if response.Code != http.StatusMethodNotAllowed {
		t.Errorf("unsupported method status = %d, want %d", response.Code, http.StatusMethodNotAllowed)
	}

	response = httptest.NewRecorder()
	handler.LogoutHandler(response, httptest.NewRequest(http.MethodPost, consts.LOGOUT_PATH, nil))
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/login" {
		t.Errorf("missing-cookie response = %d, Location %q; want redirect to /login", response.Code, response.Header().Get("Location"))
	}
}

// TestDeleteExpiredSessionsDeletesOnlyExpiredDocuments verifies cleanup
// preserves active sessions.
func TestDeleteExpiredSessionsDeletesOnlyExpiredDocuments(t *testing.T) {
	client, mock := mockdb.NewT(t)
	dbMock := mock.NewDB()
	mock.ExpectDB().WithName("sessions").WillReturn(dbMock)
	sessions := client.DB("sessions")

	expiredTime := time.Now().Add(-time.Hour)
	validTime := time.Now().Add(time.Hour)
	// Mock rows include document bodies so cleanup can scan the sessions.
	rows := mockdb.NewRows().
		AddRow(&driver.Row{
			ID:  "expired",
			Doc: strings.NewReader(`{"_id":"expired","_rev":"1-expired","username":"alice","expiryAt":"` + expiredTime.Format(time.RFC3339Nano) + `"}`),
		}).
		AddRow(&driver.Row{
			ID:  "valid",
			Doc: strings.NewReader(`{"_id":"valid","_rev":"1-valid","username":"bob","expiryAt":"` + validTime.Format(time.RFC3339Nano) + `"}`),
		})
	dbMock.ExpectAllDocs().WithOptions(kivik.IncludeDocs()).WillReturn(rows)
	dbMock.ExpectDelete().WithDocID("expired").WithOptions(kivik.Rev("1-expired")).WillReturn("2-expired")

	handler := &Handler{Sessions: sessions}
	if err := handler.DeleteExpiredSessions(context.Background()); err != nil {
		t.Fatalf("cleanup returned an error: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("database expectations were not met: %v", err)
	}
}

// TestDeleteExpiredSessionsReturnsScanErrors ensures malformed documents
// stop cleanup with an error.
func TestDeleteExpiredSessionsReturnsScanErrors(t *testing.T) {
	client, mock := mockdb.NewT(t)
	dbMock := mock.NewDB()
	mock.ExpectDB().WithName("sessions").WillReturn(dbMock)
	sessions := client.DB("sessions")
	dbMock.ExpectAllDocs().WithOptions(kivik.IncludeDocs()).WillReturn(
		mockdb.NewRows().AddRow(&driver.Row{Doc: io.NopCloser(bytes.NewReader([]byte("{")))}),
	)

	handler := &Handler{Sessions: sessions}
	if err := handler.DeleteExpiredSessions(context.Background()); err == nil {
		t.Fatal("expected malformed session document to fail cleanup")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("database expectations were not met: %v", err)
	}
}
