package auth

import (
	"errors"
	"logic/internal/consts"
	"unicode/utf8"
)

// ErrInvalidPassword is returned when a password breaks the length rule.
// The text is safe to show to the user.
var ErrInvalidPassword = errors.New("Password must be between 8 and 20 characters")

// ValidatePassword checks that a password is between 8 and 20 characters.
//
// Length is counted in characters, not bytes, so "blåbærsyltetøy" counts as
// 14 even though æ, ø and å take two bytes each. The password is not trimmed:
// spaces are allowed and count as characters.
//
// 20 characters normally fits well inside bcrypt's 72-byte limit, but 19-20
// characters that take four bytes each (emoji) would be 76-80 bytes, so the
// byte length is checked as well.
func ValidatePassword(password string) error {
	length := utf8.RuneCountInString(password)
	if length < consts.MinPasswordLength || length > consts.MaxPasswordLength {
		return ErrInvalidPassword
	}
	if len(password) > consts.MaxPasswordBytes {
		return ErrInvalidPassword
	}
	return nil
}
