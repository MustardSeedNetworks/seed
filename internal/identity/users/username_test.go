package users_test

import (
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/identity/users"
)

func TestValidateUsername(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		username string
		ok       bool
	}{
		{"default", "admin", true},
		{"shortest", "ops", true},
		{"longest", strings.Repeat("a", 64), true},
		{"punctuation", "net.ops-01_admin", true},
		{"empty", "", false},
		{"too short", "ab", false},
		{"too long", strings.Repeat("a", 65), false},
		{"space", "net ops", false},
		{"at sign", "ops@site", false},
		{"non-ascii", "opé", false},
		{"control", "ad\x00min", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := users.ValidateUsername(tt.username)
			if (err == nil) != tt.ok {
				t.Fatalf("ValidateUsername(%q) = %v, want ok=%v", tt.username, err, tt.ok)
			}
		})
	}
}
