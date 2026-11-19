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

// TestValidatePasswordAcceptsValidLengths covers the limits and the kinds of
// characters a password may contain.
func TestValidatePasswordAcceptsValidLengths(t *testing.T) {
	tests := []struct {
		name     string
		password string
	}{
		{name: "minimum length", password: "12345678"},
		{name: "maximum length", password: "12345678901234567890"},
		{name: "in between", password: "correct-horse"},
		{name: "symbols", password: `p@$$w0rd!<>&'"`},
		{name: "spaces inside", password: "four word passphrase"},
		{name: "only spaces", password: "        "},
		{name: "leading and trailing spaces", password: "  secret  "},
		{name: "norwegian letters", password: "blåbærsyltetøy"},
		{name: "eight two-byte characters", password: "øøøøøøøø"},
		{name: "twenty two-byte characters", password: strings.Repeat("å", 20)},
		{name: "twenty three-byte characters", password: strings.Repeat("€", 20)},
		{name: "eight emoji", password: strings.Repeat("😀", 8)},
		{name: "eighteen emoji is exactly 72 bytes", password: strings.Repeat("😀", 18)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := ValidatePassword(test.password); err != nil {
				t.Errorf("ValidatePassword(%q) = %v, want nil", test.password, err)
			}
		})
	}
}

// TestValidatePasswordRejectsInvalidLengths covers too short, too long and
// passwords that would not fit in bcrypt.
func TestValidatePasswordRejectsInvalidLengths(t *testing.T) {
	tests := []struct {
		name     string
		password string
	}{
		{name: "empty", password: ""},
		{name: "one character", password: "a"},
		{name: "seven characters", password: "1234567"},
		{name: "seven two-byte characters", password: "ååååååå"}, // 14 bytes, but only 7 characters
		{name: "seven emoji", password: strings.Repeat("😀", 7)},  // 28 bytes, but only 7 characters
		{name: "twenty-one characters", password: "123456789012345678901"},
		{name: "very long", password: strings.Repeat("a", 500)},
		{name: "nineteen emoji is 76 bytes", password: strings.Repeat("😀", 19)},
		{name: "twenty emoji is 80 bytes", password: strings.Repeat("😀", 20)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidatePassword(test.password)
			if !errors.Is(err, ErrInvalidPassword) {
				t.Errorf("ValidatePassword(%q) = %v, want ErrInvalidPassword", test.password, err)
			}
		})
	}
}

// TestRegisterHandlerRejectsInvalidPasswords ensures a bad password gives a
// 400 with the rule in the response, and that no account is created.
func TestRegisterHandlerRejectsInvalidPasswords(t *testing.T) {
	tests := []struct {
		name     string
		password string
	}{
		{name: "missing", password: ""},
		{name: "too short", password: "1234567"},
		{name: "too long", password: "123456789012345678901"},
		{name: "longer than bcrypt allows", password: strings.Repeat("a", 100)},
		{name: "twenty emoji", password: strings.Repeat("😀", 20)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := newMemoryHandler(t)
			body, err := json.Marshal(map[string]string{"username": "alice", "password": test.password})
			if err != nil {
				t.Fatal(err)
			}

			response := httptest.NewRecorder()
			handler.RegisterHandler(response, httptest.NewRequest(http.MethodPost, consts.REGISTER_PATH,
				strings.NewReader(string(body))))

			if response.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want %d", response.Code, http.StatusBadRequest)
			}
			if !strings.Contains(response.Body.String(), ErrInvalidPassword.Error()) {
				t.Errorf("response = %q, want the password rule", response.Body)
			}
			if err := handler.Db.Get(context.Background(), "alice").Err(); err == nil {
				t.Error("account was created despite invalid password")
			}
		})
	}
}

// TestRegisterHandlerAcceptsPasswordsAtTheLimits ensures 8 and 20 character
// passwords register and can be verified against the stored bcrypt hash.
func TestRegisterHandlerAcceptsPasswordsAtTheLimits(t *testing.T) {
	passwords := []string{
		"12345678",
		"12345678901234567890",
		strings.Repeat("å", 20),
		strings.Repeat("😀", 18),
	}

	for _, password := range passwords {
		t.Run(password, func(t *testing.T) {
			handler := newMemoryHandler(t)
			body, err := json.Marshal(map[string]string{"username": "alice", "password": password})
			if err != nil {
				t.Fatal(err)
			}

			response := httptest.NewRecorder()
			handler.RegisterHandler(response, httptest.NewRequest(http.MethodPost, consts.REGISTER_PATH,
				strings.NewReader(string(body))))
			if response.Code != http.StatusCreated {
				t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusCreated, response.Body)
			}

			// The registered password must work for login.
			response = httptest.NewRecorder()
			handler.LoginHandler(response, httptest.NewRequest(http.MethodPost, consts.LOGIN_PATH,
				strings.NewReader(string(body))))
			if response.Code != http.StatusOK {
				t.Errorf("login status = %d, want %d: %s", response.Code, http.StatusOK, response.Body)
			}
		})
	}
}
