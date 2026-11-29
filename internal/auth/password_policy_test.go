package auth_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	fndpw "github.com/MustardSeedNetworks/foundation/pkg/password"
	"github.com/MustardSeedNetworks/foundation/pkg/passwordpolicy"

	"github.com/MustardSeedNetworks/seed/internal/auth"
)

// strongPassphrase scores 4 and carries no character classes beyond lower
// case and spaces, so accepting it proves the class rule is gone.
const strongPassphrase = "quokka lantern orbit marmalade thistle"

// hibpAlwaysClean returns a server that says "no match" for everything.
func hibpAlwaysClean(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte("0000000000000000000000000000000000A:0\r\n"))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestCheckPassword(t *testing.T) {
	breachedPassword := "Tr0ub4dor&3-Long-Enough-And-Strong-2026!"
	tests := []struct {
		name        string
		password    string
		hibp        string // "", "clean", "breached", "down"
		wantReason  error
		wantChecked bool
		wantBreach  int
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
		{name: "breach lookup is off by default", password: breachedPassword, hibp: "breached-disabled"},
		{name: "opted-in lookup finds nothing", password: strongPassphrase, hibp: "clean", wantChecked: true},
		{
			name: "opted-in lookup rejects a breached password", password: breachedPassword, hibp: "breached",
			wantReason: passwordpolicy.ErrBreached, wantChecked: true, wantBreach: 12345,
		},
		{name: "unreachable HIBP never rejects", password: strongPassphrase, hibp: "down"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useHIBP(t, tt.hibp, breachedPassword)

			res, err := auth.CheckPassword(t.Context(), tt.password, []string{"admin"})
			if tt.wantReason == nil {
				if err != nil {
					t.Fatalf("CheckPassword: %v (score %d)", err, res.Score)
				}
			} else if !errors.Is(err, tt.wantReason) {
				t.Fatalf("CheckPassword error = %v, want %v (score %d)", err, tt.wantReason, res.Score)
			}
			if res.BreachChecked != tt.wantChecked {
				t.Errorf("BreachChecked = %v, want %v", res.BreachChecked, tt.wantChecked)
			}
			if tt.hibp == "down" && res.BreachErr == nil {
				t.Error("BreachErr = nil, want the lookup failure recorded")
			}
			assertBreach(t, res, err, tt.hibp, tt.wantChecked, tt.wantBreach)
		})
	}
}

// useHIBP points the checker at a test double: "clean" finds nothing,
// "breached" knows breachedPassword, "breached-disabled" knows it but leaves
// the opt-in off, and "down" is a closed port. Empty means no setup.
func useHIBP(t *testing.T, mode, breachedPassword string) {
	t.Helper()
	switch mode {
	case "clean":
		t.Cleanup(auth.SetHIBPEndpointForTest(hibpAlwaysClean(t).URL + "/"))
	case "breached", "breached-disabled":
		srv := hibpServer(t, breachedPassword, 12345)
		t.Cleanup(srv.Close)
		t.Cleanup(auth.SetHIBPEndpointForTest(srv.URL + "/"))
	case "down":
		t.Cleanup(auth.SetHIBPEndpointForTest("http://127.0.0.1:1/"))
	default:
		return
	}
	if mode != "breached-disabled" {
		t.Setenv("SEED_ENABLE_HIBP", "1")
	}
}

func assertBreach(t *testing.T, res passwordpolicy.Result, err error, mode string, wantChecked bool, wantCount int) {
	t.Helper()
	if res.BreachChecked != wantChecked {
		t.Errorf("BreachChecked = %v, want %v", res.BreachChecked, wantChecked)
	}
	if mode == "down" && res.BreachErr == nil {
		t.Error("BreachErr = nil, want the lookup failure recorded")
	}
	var rej *passwordpolicy.Rejection
	if errors.As(err, &rej) && rej.BreachCount != wantCount {
		t.Errorf("BreachCount = %d, want %d", rej.BreachCount, wantCount)
	}
}
