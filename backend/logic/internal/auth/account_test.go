package auth

import (
	"context"
	"logic/internal/consts"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	accountUser     = "alice"
	accountPassword = "secret123"
	accountSession  = "session-id"
)

// newAccountHandler gives a handler with the user alice and a valid session
// for her. The cookie logs requests in as alice.
func newAccountHandler(t *testing.T) (*Handler, *http.Cookie) {
	t.Helper()

	handler := newMemoryHandler(t)

	// MinCost keeps the tests fast. The handlers accept a hash of any cost.
	hash, err := bcrypt.GenerateFromPassword([]byte(accountPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	user := User{Username: accountUser, Password: string(hash)}
	if _, err := handler.Db.Put(context.Background(), accountUser, user); err != nil {
		t.Fatal(err)
	}

	putSession(t, handler.Sessions, Session{
		Username:  accountUser,
		SessionId: accountSession,
		ExpiryAt:  time.Now().Add(time.Hour),
	})

	return handler, &http.Cookie{Name: "sessionToken", Value: accountSession}
}

// accountRequest builds a request with a JSON body, logged in when cookie is not nil.
func accountRequest(method, path, body string, cookie *http.Cookie) *http.Request {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if cookie != nil {
		request.AddCookie(cookie)
	}
	return request
}

// storedPassword reads the password hash that is saved for alice.
func storedPassword(t *testing.T, handler *Handler) string {
	t.Helper()

	var user User
	if err := handler.Db.Get(context.Background(), accountUser).ScanDoc(&user); err != nil {
		t.Fatalf("could not read user: %v", err)
	}
	return user.Password
}

// TestChangePasswordHandlerStoresNewHash checks that the new password is
// saved as a hash and that the old password stops working.
func TestChangePasswordHandlerStoresNewHash(t *testing.T) {
	handler, cookie := newAccountHandler(t)

	response := httptest.NewRecorder()
	handler.ChangePasswordHandler(response, accountRequest(http.MethodPost, consts.PASSWORD_PATH,
		`{"currentPassword":"secret123","newPassword":"newsecret456"}`, cookie))

	if response.Code != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d: %s", http.StatusNoContent, response.Code, response.Body)
	}

	hash := storedPassword(t, handler)
	if hash == "newsecret456" {
		t.Fatal("password was stored in plaintext")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte("newsecret456")); err != nil {
		t.Errorf("stored hash does not match the new password: %v", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(accountPassword)); err == nil {
		t.Error("the old password still matches the stored hash")
	}

	// The session that changed the password is still logged in
	if err := handler.Sessions.Get(context.Background(), accountSession).Err(); err != nil {
		t.Errorf("the current session was deleted: %v", err)
	}
}

// TestChangePasswordHandlerRejectsInvalidRequests checks every way the
// request can be refused, and that the password is left alone each time.
func TestChangePasswordHandlerRejectsInvalidRequests(t *testing.T) {
	tests := []struct {
		name     string
		method   string
		body     string
		loggedIn bool
		want     int
	}{
		{name: "unsupported method", method: http.MethodGet, body: `{}`, loggedIn: true, want: http.StatusMethodNotAllowed},
		{name: "not logged in", method: http.MethodPost, body: `{"currentPassword":"secret123","newPassword":"newsecret456"}`, loggedIn: false, want: http.StatusUnauthorized},
		{name: "invalid JSON", method: http.MethodPost, body: `{`, loggedIn: true, want: http.StatusBadRequest},
		{name: "wrong current password", method: http.MethodPost, body: `{"currentPassword":"wrong-one","newPassword":"newsecret456"}`, loggedIn: true, want: http.StatusForbidden},
		{name: "new password too short", method: http.MethodPost, body: `{"currentPassword":"secret123","newPassword":"short"}`, loggedIn: true, want: http.StatusBadRequest},
		{name: "new password too long", method: http.MethodPost, body: `{"currentPassword":"secret123","newPassword":"123456789012345678901"}`, loggedIn: true, want: http.StatusBadRequest},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler, cookie := newAccountHandler(t)
			if !test.loggedIn {
				cookie = nil
			}
			before := storedPassword(t, handler)

			response := httptest.NewRecorder()
			handler.ChangePasswordHandler(response, accountRequest(test.method, consts.PASSWORD_PATH, test.body, cookie))

			if response.Code != test.want {
				t.Errorf("status = %d, want %d", response.Code, test.want)
			}
			if after := storedPassword(t, handler); after != before {
				t.Error("the stored password changed on a refused request")
			}
		})
	}
}

// TestDeleteAccountHandlerDeletesUserAndSession checks that the user and the
// session are gone and that the cookie is cleared.
func TestDeleteAccountHandlerDeletesUserAndSession(t *testing.T) {
	handler, cookie := newAccountHandler(t)

	response := httptest.NewRecorder()
	handler.DeleteAccountHandler(response, accountRequest(http.MethodDelete, consts.ACCOUNT_PATH,
		`{"password":"secret123"}`, cookie))

	if response.Code != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d: %s", http.StatusNoContent, response.Code, response.Body)
	}
	if err := handler.Db.Get(context.Background(), accountUser).Err(); err == nil {
		t.Error("the user document was not deleted")
	}
	if err := handler.Sessions.Get(context.Background(), accountSession).Err(); err == nil {
		t.Error("the session was not deleted")
	}
	cookies := response.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "sessionToken" || cookies[0].MaxAge >= 0 {
		t.Errorf("the session cookie was not cleared: %+v", cookies)
	}
}

// TestDeleteAccountHandlerRejectsInvalidRequests checks that a refused
// request leaves the user in place.
func TestDeleteAccountHandlerRejectsInvalidRequests(t *testing.T) {
	tests := []struct {
		name     string
		method   string
		body     string
		loggedIn bool
		want     int
	}{
		{name: "unsupported method", method: http.MethodPost, body: `{"password":"secret123"}`, loggedIn: true, want: http.StatusMethodNotAllowed},
		{name: "not logged in", method: http.MethodDelete, body: `{"password":"secret123"}`, loggedIn: false, want: http.StatusUnauthorized},
		{name: "invalid JSON", method: http.MethodDelete, body: `{`, loggedIn: true, want: http.StatusBadRequest},
		{name: "wrong password", method: http.MethodDelete, body: `{"password":"wrong-one"}`, loggedIn: true, want: http.StatusForbidden},
		{name: "missing password", method: http.MethodDelete, body: `{}`, loggedIn: true, want: http.StatusForbidden},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler, cookie := newAccountHandler(t)
			if !test.loggedIn {
				cookie = nil
			}

			response := httptest.NewRecorder()
			handler.DeleteAccountHandler(response, accountRequest(test.method, consts.ACCOUNT_PATH, test.body, cookie))

			if response.Code != test.want {
				t.Errorf("status = %d, want %d", response.Code, test.want)
			}
			if err := handler.Db.Get(context.Background(), accountUser).Err(); err != nil {
				t.Errorf("the user was deleted on a refused request: %v", err)
			}
		})
	}
}

// TestReplacePlayerSwapsOnlyTheDeletedUser checks the change that is made to
// each archived match when an account is deleted.
func TestReplacePlayerSwapsOnlyTheDeletedUser(t *testing.T) {
	match := map[string]interface{}{
		"_id":     "match-1",
		"game":    "ticTacToe",
		"players": []interface{}{"alice", "bob"},
		"winner":  "player1",
	}

	if !replacePlayer(match, "alice") {
		t.Fatal("expected the match to change")
	}
	players := match["players"].([]interface{})
	if players[0] != DeletedUsername || players[1] != "bob" {
		t.Errorf("players = %v, want [%s bob]", players, DeletedUsername)
	}
	if match["winner"] != "player1" || match["game"] != "ticTacToe" {
		t.Errorf("other fields of the match changed: %v", match)
	}

	if replacePlayer(match, "carol") {
		t.Error("a match without the user was reported as changed")
	}
	if replacePlayer(map[string]interface{}{"_id": "_design/index"}, "alice") {
		t.Error("a document without players was reported as changed")
	}
	if err := ValidateUsername(DeletedUsername); err == nil {
		t.Error("the placeholder name is a valid username, so a user could register it")
	}
}
