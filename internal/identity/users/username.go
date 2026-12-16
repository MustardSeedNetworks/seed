package users

import (
	"errors"
	"fmt"
)

// MinUsernameLen and MaxUsernameLen mirror the users table's CHECK constraint.
const (
	MinUsernameLen = 3
	MaxUsernameLen = 64
)

// ValidateUsername is the rule for every local account, the first-run admin
// included: 3 to 64 ASCII letters, digits, dots, dashes and underscores. It is
// stricter than foundation's setup rule because the admin is a row in the same
// table as every other user.
func ValidateUsername(name string) error {
	if len(name) < MinUsernameLen {
		return fmt.Errorf("username must be at least %d characters", MinUsernameLen)
	}
	if len(name) > MaxUsernameLen {
		return fmt.Errorf("username must be at most %d characters", MaxUsernameLen)
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z',
			r >= 'A' && r <= 'Z',
			r >= '0' && r <= '9',
			r == '.', r == '-', r == '_':
		default:
			return errors.New("username may contain only letters, digits, dot, dash, underscore")
		}
	}
	return nil
}
