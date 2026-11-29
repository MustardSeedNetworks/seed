package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
