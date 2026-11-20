package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"logic/internal/consts"
)

// TestValidateUsernameAcceptsSafeNames covers the allowed characters and length limits.
func TestValidateUsernameAcceptsSafeNames(t *testing.T) {
	usernames := []string{
		"alice",
		"Bob",
		"abc",                  // minimum length
		"abcdefghij0123456789", // maximum length
		"player_1",
		"player-1",
		"123",
		"1_a",
		"a--",
		"XxSniperxX",
	}

	for _, username := range usernames {
		t.Run(username, func(t *testing.T) {
			if err := ValidateUsername(username); err != nil {
				t.Errorf("ValidateUsername(%q) = %v, want nil", username, err)
			}
		})
	}
}

// TestValidateUsernameRejectsUnsafeNames covers script injection, reserved
// CouchDB IDs, whitespace, non-ASCII lookalikes and length limits.
func TestValidateUsernameRejectsUnsafeNames(t *testing.T) {
	tests := []struct {
		name     string
		username string
	}{
		{name: "empty", username: ""},
		{name: "too short", username: "ab"},
		{name: "too long", username: "abcdefghij0123456789x"},
		{name: "script tag", username: "<script>alert(1)</script>"},
		{name: "short script tag", username: "<b>hi</b>"},
		{name: "image onerror", username: "<img src=x onerror=1>"},
		{name: "less than", username: "a<b"},
		{name: "greater than", username: "a>b"},
		{name: "ampersand", username: "tom&jerry"},
		{name: "html entity", username: "&lt;b&gt;"},
		{name: "single quote", username: "o'brien"},
		{name: "double quote", username: `say"hi"`},
		{name: "backtick", username: "a`b`c"},
		{name: "inner space", username: "alice bob"},
		{name: "tab", username: "alice\tbob"},
		{name: "newline", username: "alice\nbob"},
		{name: "carriage return", username: "alice\rbob"},
		{name: "null byte", username: "alice\x00"},
		{name: "slash", username: "alice/bob"},
		{name: "backslash", username: `alice\bob`},
		{name: "dot", username: "alice.bob"},
		{name: "path traversal", username: "../admin"},
		{name: "leading underscore", username: "_alice"},
		{name: "couchdb design doc", username: "_design/users"},
		{name: "couchdb all docs", username: "_all_docs"},
		{name: "leading hyphen", username: "-alice"},
		{name: "at sign", username: "alice@home"},
		{name: "percent encoding", username: "%3Cscript%3E"},
		{name: "colon", username: "javascript:x"},
		{name: "parentheses", username: "alert(1)"},
		{name: "equals", username: "a=b"},
		{name: "norwegian letters", username: "bjørn"},
		{name: "cyrillic lookalike", username: "аlice"}, // first letter is Cyrillic
		{name: "emoji", username: "alice😀"},
		{name: "zero width space", username: "ali​ce"},
		{name: "right to left override", username: "ali‮ce"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateUsername(test.username)
			if !errors.Is(err, ErrInvalidUsername) {
				t.Errorf("ValidateUsername(%q) = %v, want ErrInvalidUsername", test.username, err)
			}
		})
	}
}

// TestRegisterHandlerRejectsUnsafeUsernames ensures unsafe usernames are
// refused with 400 and never reach the database.
func TestRegisterHandlerRejectsUnsafeUsernames(t *testing.T) {
	usernames := []string{
		"<script>alert(1)</script>",
		"<img src=x onerror=1>",
		"a<b",
		"o'brien",
		"alice bob",
		"_design/users",
		"_alice",
		"ab",
		"abcdefghij0123456789x",
		"bjørn",
	}

	for _, username := range usernames {
		t.Run(username, func(t *testing.T) {
			handler := newMemoryHandler(t)
			body, err := json.Marshal(map[string]string{"username": username, "password": "secret123"})
			if err != nil {
				t.Fatal(err)
			}

			response := httptest.NewRecorder()
			handler.RegisterHandler(response, httptest.NewRequest(http.MethodPost, consts.REGISTER_PATH,
				strings.NewReader(string(body))))

			if response.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want %d", response.Code, http.StatusBadRequest)
			}
			if strings.Contains(response.Body.String(), username) {
				t.Errorf("error response echoes the rejected username: %s", response.Body)
			}
			if err := handler.Db.Get(context.Background(), username).Err(); err == nil {
				t.Errorf("unsafe username %q was stored", username)
			}
		})
	}
}

// TestRegisterHandlerValidatesAfterTrimming ensures surrounding spaces are
// removed before the rules are applied.
func TestRegisterHandlerValidatesAfterTrimming(t *testing.T) {
	handler := newMemoryHandler(t)

	response := httptest.NewRecorder()
	handler.RegisterHandler(response, httptest.NewRequest(http.MethodPost, consts.REGISTER_PATH,
		strings.NewReader(`{"username":"  player_1  ","password":"secret123"}`)))
	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusCreated, response.Body)
	}
	if err := handler.Db.Get(context.Background(), "player_1").Err(); err != nil {
		t.Errorf("trimmed username was not stored: %v", err)
	}

	// Two characters plus padding is still too short.
	response = httptest.NewRecorder()
	handler.RegisterHandler(response, httptest.NewRequest(http.MethodPost, consts.REGISTER_PATH,
		strings.NewReader(`{"username":"  ab  ","password":"secret123"}`)))
	if response.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}

// TestRegisterHandlerExplainsTakenUsername ensures a taken username gets a
// message the frontend can show, and that the first account is left untouched.
func TestRegisterHandlerExplainsTakenUsername(t *testing.T) {
	handler := newMemoryHandler(t)
	register := func(password string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		handler.RegisterHandler(response, httptest.NewRequest(http.MethodPost, consts.REGISTER_PATH,
			strings.NewReader(`{"username":"alice","password":"`+password+`"}`)))
		return response
	}

	if response := register("secret123"); response.Code != http.StatusCreated {
		t.Fatalf("first registration status = %d, want %d: %s", response.Code, http.StatusCreated, response.Body)
	}

	response := register("another123")
	if response.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", response.Code, http.StatusBadRequest)
	}
	if got := strings.TrimSpace(response.Body.String()); got != "Username already exists" {
		t.Errorf("message = %q, want %q", got, "Username already exists")
	}

	// The original password must still be the one that works.
	login := httptest.NewRecorder()
	handler.LoginHandler(login, httptest.NewRequest(http.MethodPost, consts.LOGIN_PATH,
		strings.NewReader(`{"username":"alice","password":"secret123"}`)))
	if login.Code != http.StatusOK {
		t.Errorf("login with the original password = %d, want %d", login.Code, http.StatusOK)
	}
}
