package auth

import (
	"errors"
	"logic/internal/consts"
)

// ErrInvalidUsername is returned when a username breaks the rules below.
var ErrInvalidUsername = errors.New(
	"Username must be 3-20 characters, start with a letter or number, " +
		"and contain only letters (a-z), numbers, underscores and hyphens")

func ValidateUsername(username string) error {
	if len(username) < consts.MinUsernameLength || len(username) > consts.MaxUsernameLength {
		return ErrInvalidUsername
	}

	for i := 0; i < len(username); i++ {
		c := username[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
			// always allowed
		case (c == '_' || c == '-') && i > 0:
			// allowed, but not as the first character
		default:
			return ErrInvalidUsername
		}
	}
	return nil
}
