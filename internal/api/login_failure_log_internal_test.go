package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"
)

// People type passwords into the username field. A failed login logs the
// username only when it names an existing account; an unknown one never
// reaches the log, in any record.
func TestFailedLoginNeverLogsAnUnknownUsername(t *testing.T) {
	tests := []struct {
		name      string
		username  string
		wantInLog bool
	}{
		{"unknown username is not logged", "hunter2-Typed-Into-The-Wrong-Box", false},
		{"existing account is logged", "admin", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, _, _ := usersTestSetup(t)
			s.loginLimiter = NewRateLimiter(DefaultRateLimitConfig())
			t.Cleanup(s.loginLimiter.Stop)

			body, _ := json.Marshal(LoginRequest{Username: tt.username, Password: "wrong password entirely"})
			var code int
			records := captureLogs(t, func() {
				w := httptest.NewRecorder()
				s.handleLogin(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body)))
				code = w.Code
			})
			if code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", code)
			}

			if !logHasEvent(records, "auth.login.failed") {
				t.Fatalf("no auth.login.failed record in %v", records)
			}
			found := logMentions(records, tt.username)
			if found != tt.wantInLog {
				t.Errorf("username in log = %v, want %v; records %v", found, tt.wantInLog, records)
			}
		})
	}
}

func logHasEvent(records []map[string]any, event string) bool {
	for _, r := range records {
		if r["event"] == event {
			return true
		}
	}
	return false
}

// logMentions reports whether text appears anywhere in any record.
func logMentions(records []map[string]any, text string) bool {
	for _, r := range records {
		if strings.Contains(fmt.Sprint(r), text) {
			return true
		}
	}
	return false
}

// Sign-in never tells an attacker whether an account exists. The lockout is
// per client address, not per account, so a wrong password for a real account
// and any password for an unknown name answer byte for byte the same (the
// request ID aside), before the pause and during it; and the pause is
// rate_limited with when to retry, never "invalid credentials".
func TestLoginFailuresDoNotRevealAccounts(t *testing.T) {
	s, _, _ := usersTestSetup(t)
	s.loginLimiter = NewRateLimiter(DefaultRateLimitConfig())
	t.Cleanup(func() { s.loginLimiter.Stop() })

	login := func(username string) (int, http.Header, apierr.Body) {
		body, _ := json.Marshal(LoginRequest{Username: username, Password: "wrong password entirely"})
		w := httptest.NewRecorder()
		s.handleLogin(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body)))
		var resp apierr.Body
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode %q: %v", w.Body.String(), err)
		}
		resp.RequestID = ""
		return w.Code, w.Header(), resp
	}

	// A fresh limiter per comparison keeps both sides at the same count.
	compare := func(phase string, paused bool, wantStatus int, wantCode apierr.Code) {
		t.Helper()
		realStatus, realHeader, known := login("admin")
		s.loginLimiter.Stop()
		s.loginLimiter = NewRateLimiter(DefaultRateLimitConfig())
		if paused {
			for range DefaultRateLimitConfig().MaxAttempts {
				login("admin")
			}
		}
		ghostStatus, ghostHeader, ghost := login("no-such-account")
		if realStatus != wantStatus || known.Code != wantCode || known.Hint == "" {
			t.Errorf(
				"%s: real account = %d %+v, want %d %s with a hint",
				phase,
				realStatus,
				known,
				wantStatus,
				wantCode,
			)
		}
		if realStatus != ghostStatus || !reflect.DeepEqual(known, ghost) ||
			realHeader.Get("Retry-After") != ghostHeader.Get("Retry-After") {
			t.Errorf("%s: real account %d %+v (Retry-After %q) differs from unknown name %d %+v (Retry-After %q)",
				phase, realStatus, known, realHeader.Get("Retry-After"),
				ghostStatus, ghost, ghostHeader.Get("Retry-After"))
		}
	}

	compare("first failure", false, http.StatusUnauthorized, apierr.Unauthenticated)

	for range DefaultRateLimitConfig().MaxAttempts {
		login("admin")
	}
	compare("paused", true, http.StatusTooManyRequests, apierr.RateLimited)
}
