package auth_test

import (
	"errors"
	"strings"
	"testing"

	fndpw "github.com/MustardSeedNetworks/foundation/pkg/password"
	"github.com/MustardSeedNetworks/foundation/pkg/passwordpolicy"

	"github.com/MustardSeedNetworks/seed/internal/auth"
)

// strongPassphrase scores 4 and carries no character classes beyond lower
// case and spaces, so accepting it proves the class rule is gone.
const strongPassphrase = "quokka lantern orbit marmalade thistle"

func TestCheckPassword(t *testing.T) {
	t.Setenv("SEED_ENABLE_HIBP", "")
	tests := []struct {
		name       string
		password   string
		wantReason error
	}{
		{name: "passphrase without classes is accepted", password: strongPassphrase},
		{name: "too short", password: "Aa1!short", wantReason: passwordpolicy.ErrTooShort},
		{
			name:       "over the hash limit",
			password:   strings.Repeat("x", fndpw.MaxBytes+1),
			wantReason: passwordpolicy.ErrTooLong,
		},
		{
			name:       "classes do not rescue a guessable password",
			password:   "Password1234!",
			wantReason: passwordpolicy.ErrTooWeak,
		},
		{name: "built from the username", password: "adminadminadmin2", wantReason: passwordpolicy.ErrTooWeak},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := auth.CheckPassword(t.Context(), tt.password, []string{"admin"})
			if tt.wantReason == nil {
				if err != nil {
					t.Fatalf("CheckPassword: %v (score %d)", err, res.Score)
				}
			} else if !errors.Is(err, tt.wantReason) {
				t.Fatalf("CheckPassword error = %v, want %v (score %d)", err, tt.wantReason, res.Score)
			}
			if res.BreachChecked || res.BreachErr != nil {
				t.Error("a breach lookup ran without the opt-in")
			}
		})
	}
}

// TestBreachCheckRequiresExplicitOptIn pins seed's policy over foundation's
// HIBP client: the lookup is wired in only for SEED_ENABLE_HIBP=1 exactly,
// and then names seed to the API.
func TestBreachCheckRequiresExplicitOptIn(t *testing.T) {
	for _, value := range []string{"", "0", "false", "true", "invalid", " 1 ", "1"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("SEED_ENABLE_HIBP", value)
			checker := auth.ExportBreachChecker()
			if value != "1" {
				if checker != nil {
					t.Fatalf("checker = %#v, want none without the opt-in", checker)
				}
				return
			}
			hibp, ok := checker.(passwordpolicy.HIBP)
			if !ok {
				t.Fatalf("checker = %T, want passwordpolicy.HIBP", checker)
			}
			if hibp.Endpoint != passwordpolicy.HIBPEndpoint || hibp.UserAgent != "seed/security-check" {
				t.Errorf("checker = %+v, want the public endpoint and seed's user agent", hibp)
			}
		})
	}
}
