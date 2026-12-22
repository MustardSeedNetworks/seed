// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/identity/mfa"
)

var errStoreRead = errors.New("injected: database is locked")

type unreadableTOTP struct{ mfa.Store }

func (unreadableTOTP) GetTOTP(context.Context, string) (string, bool, error) {
	return "", false, errStoreRead
}

type unreadableLock struct{ auth.UserStore }

func (unreadableLock) IsLocked(context.Context, string) (bool, error) { return false, errStoreRead }

type unreadableHash struct{ auth.UserStore }

func (unreadableHash) GetPasswordHash(context.Context, string) (string, error) {
	return "", errStoreRead
}

// Every read a password sign-in depends on: when it fails, the right password
// opens no session, the answer does not say which read failed, the refusal is
// audited, and neither the address limiter nor the account lock counts it.
func TestLoginRefusesWhenASignInReadFails(t *testing.T) {
	tests := []struct {
		name   string
		inject func(*Server, *database.DB)
	}{
		{"second factor", func(s *Server, _ *database.DB) { s.identityMFA = unreadableTOTP{s.identityMFA} }},
		{"account lock", func(s *Server, db *database.DB) {
			s.authMgr.SetUserStore(unreadableLock{database.NewUserStoreAdapter(db)})
		}},
		{"password hash", func(s *Server, db *database.DB) {
			s.authMgr.SetUserStore(unreadableHash{database.NewUserStoreAdapter(db)})
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, db := stepUpServer(t)
			enrolTOTP(t, db, "oper")
			tt.inject(s, db)

			body := `{"username":"oper","password":"` + stepUpPassword + `"}`
			req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(body))
			uncounted := expectNoAttemptCounted(t, s, db, req, "oper")
			var w *httptest.ResponseRecorder
			records := captureLogs(t, func() { w = serveRouted(s, req) })

			if w.Code != http.StatusInternalServerError {
				t.Errorf("status = %d, want 500: %s", w.Code, w.Body)
			}
			expectNoCredential(t, w)
			for _, leak := range []string{"oper", "injected", "factor", "lock"} {
				if strings.Contains(w.Body.String(), leak) {
					t.Errorf("the answer names %q: %s", leak, w.Body)
				}
			}
			if !logHasEvent(records, "auth.forbidden") || logHasEvent(records, "auth.login") {
				t.Errorf("want auth.forbidden and no auth.login in %v", records)
			}
			uncounted()
		})
	}
}

func enrolTOTP(t *testing.T, db *database.DB, username string) {
	t.Helper()
	if err := db.SetTOTPSecret(t.Context(), username, "JBSWY3DPEHPK3PXP"); err != nil {
		t.Fatal(err)
	}
	if err := db.EnableTOTP(t.Context(), username); err != nil {
		t.Fatal(err)
	}
}

// expectNoCredential fails when w carries a session cookie or any token.
func expectNoCredential(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if cookies := w.Result().Cookies(); len(cookies) != 0 {
		t.Errorf("the refusal set %d cookies, so it opened a session", len(cookies))
	}
	if body := w.Body.String(); strings.Contains(body, `"token"`) || strings.Contains(body, `"mfaToken"`) {
		t.Errorf("the refusal carries a token")
	}
}

// expectNoAttemptCounted notes the attempts req's address has left; the
// returned check fails when that, or username's failure count, has moved.
func expectNoAttemptCounted(t *testing.T, s *Server, db *database.DB, req *http.Request, username string) func() {
	t.Helper()
	client := s.proxies.ClientIP(req)
	before := s.loginRateLimiter().Peek(client).Remaining
	return func() {
		t.Helper()
		if after := s.loginRateLimiter().Peek(client).Remaining; after != before {
			t.Errorf("address attempts left %d -> %d, want unchanged", before, after)
		}
		if user, err := db.GetUser(t.Context(), username); err != nil || user.FailedAttempts != 0 {
			t.Errorf("a failed attempt was counted, or the user is unreadable: %v", err)
		}
	}
}

// The other routes that re-check a password give nothing away either: no
// step-up token, no password change, no factor removed, no attempt counted.
func TestPasswordRechecksRefuseWhenTheLockCannotBeRead(t *testing.T) {
	tests := []struct {
		name, method, path, body string
		want                     int
	}{
		{
			"step-up", http.MethodPost, "/api/v1/auth/step-up",
			`{"password":"` + stepUpPassword + `"}`, http.StatusServiceUnavailable,
		},
		{
			"own password change", http.MethodPatch, "/api/v1/users/admin",
			`{"password":"quokka lantern orbit marmalade thistle","currentPassword":"` + stepUpPassword + `"}`,
			http.StatusInternalServerError,
		},
		{
			"two-factor removal", http.MethodPost, "/api/v1/auth/totp/disable",
			`{"password":"` + stepUpPassword + `","code":"000000"}`, http.StatusInternalServerError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ResetMFAAttempts()
			t.Cleanup(ResetMFAAttempts)
			s, db := stepUpServer(t)
			req := newBrowsers(s).request(t, tt.method, tt.path, "admin", tt.body)
			s.authMgr.SetUserStore(unreadableLock{database.NewUserStoreAdapter(db)})
			uncounted := expectNoAttemptCounted(t, s, db, req, "admin")

			w := serveRouted(s, req)
			if w.Code != tt.want {
				t.Errorf("status = %d, want %d: %s", w.Code, tt.want, w.Body)
			}
			expectNoCredential(t, w)
			uncounted()
			if len(mfaAttempts.failures["admin"]) != 0 {
				t.Error("the refusal counted as a wrong code")
			}
		})
	}
}
