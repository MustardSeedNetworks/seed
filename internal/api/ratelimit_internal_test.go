package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/ratelimit"
)

func TestLoginLimiterPolicy(t *testing.T) {
	tests := []struct {
		name     string
		env      string
		attempts int
	}{
		{name: "default", attempts: defaultLoginMaxAttempts},
		{name: "E2E override", env: "40", attempts: 40},
		{name: "non-positive override ignored", env: "0", attempts: defaultLoginMaxAttempts},
		{name: "malformed override ignored", env: "many", attempts: defaultLoginMaxAttempts},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(loginMaxAttemptsEnv, tt.env)
			l := newLoginLimiter()
			for i := range tt.attempts {
				if !l.Peek("192.0.2.1").Allowed {
					t.Fatalf("paused after %d failures, want %d allowed", i, tt.attempts)
				}
				l.Allow("192.0.2.1")
			}
			d := l.Peek("192.0.2.1")
			if d.Allowed {
				t.Fatalf("not paused after %d failures", tt.attempts)
			}
			want := loginWindow / time.Duration(tt.attempts)
			if d.RetryAfter > want || d.RetryAfter < want-time.Second {
				t.Fatalf("RetryAfter = %s, want about %s", d.RetryAfter, want)
			}
			if !l.Peek("192.0.2.2").Allowed {
				t.Fatal("another client was paused by this one's failures")
			}
		})
	}
}

func TestWholeMinutes(t *testing.T) {
	for d, want := range map[time.Duration]int{
		0:                            1,
		time.Second:                  1,
		time.Minute:                  1,
		time.Minute + time.Second:    2,
		3 * time.Minute:              3,
		15*time.Minute - time.Second: 15,
	} {
		if got := wholeMinutes(d); got != want {
			t.Errorf("wholeMinutes(%s) = %d, want %d", d, got, want)
		}
	}
}

// The endpoint limiter answers in the fleet error shape with Retry-After,
// and keys on the --trusted-proxies client so clients behind one proxy do
// not share a budget.
func TestEndpointRateLimit(t *testing.T) {
	proxies, err := ratelimit.ParseTrustedProxies("127.0.0.1,::1")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{proxies: proxies, endpointLimiter: newEndpointLimiter()}
	h := s.endpointRateLimit(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	call := func(client string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/scan", http.NoBody)
		req.RemoteAddr = "127.0.0.1:40000"
		req.Header.Set("X-Forwarded-For", client)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}

	for i := range endpointMaxRequests {
		if w := call("198.51.100.10"); w.Code != http.StatusNoContent {
			t.Fatalf("request %d: status %d, want 204", i, w.Code)
		}
	}
	w := call("198.51.100.10")
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Fatalf("over budget: status %d Retry-After %q, want 429 with Retry-After",
			w.Code, w.Header().Get("Retry-After"))
	}
	if other := call("198.51.100.11"); other.Code != http.StatusNoContent {
		t.Fatalf("second client behind the proxy: status %d, want its own budget", other.Code)
	}
}

// Forwarded headers name the client only when the TCP peer is a
// --trusted-proxies hop. The login limiter and the audit record key on the
// same address either way, so a pause and the log that explains it agree.
func TestLoginKeysLimiterAndLogOnOneClientAddress(t *testing.T) {
	tests := []struct {
		name    string
		peer    string
		xff     string
		wantKey string
	}{
		{"untrusted peer cannot spoof X-Forwarded-For", "203.0.113.7:40000", "198.51.100.10", "203.0.113.7"},
		{"trusted proxy names the client", "127.0.0.1:40000", "198.51.100.10", "198.51.100.10"},
		{"client-chosen leftmost entry is ignored", "127.0.0.1:40000", "192.0.2.99, 198.51.100.10", "198.51.100.10"},
		{"trusted proxy without a header is the client", "127.0.0.1:40000", "", "127.0.0.1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, _, _ := usersTestSetup(t)
			proxies, err := ratelimit.ParseTrustedProxies("127.0.0.1,::1")
			if err != nil {
				t.Fatal(err)
			}
			s.proxies = proxies
			s.loginLimiter = newLoginLimiter()

			body, _ := json.Marshal(LoginRequest{Username: "admin", Password: "wrong password entirely"})
			records := captureLogs(t, func() {
				req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
				req.RemoteAddr = tt.peer
				if tt.xff != "" {
					req.Header.Set("X-Forwarded-For", tt.xff)
				}
				s.handleLogin(httptest.NewRecorder(), req)
			})

			if got := logClientIP(records, "auth.login.failed"); got != tt.wantKey {
				t.Errorf("auth.login.failed client_ip = %q, want %q", got, tt.wantKey)
			}
			if s.loginLimiter.Peek(tt.wantKey).Remaining == loginMaxAttempts() {
				t.Errorf("failure not charged to %s", tt.wantKey)
			}
		})
	}
}

// A rejected API token is logged against the trusted-proxy client, the
// same address every other auth record names.
func TestAPITokenRejectionLogsForwardedClient(t *testing.T) {
	s, mgr, db := apiTokenTestSetup(t)
	mgr.StartTrial()
	proxies, err := ratelimit.ParseTrustedProxies("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	plaintext := insertPAT(t, db, "carol")
	unresolvable := func(context.Context, string) (string, error) {
		return "", errors.New("client identity unavailable")
	}
	mw := apiTokenMiddleware(s.identityTokens, unresolvable, proxies, http.NotFoundHandler())

	records := captureLogs(t, func() {
		req := httptest.NewRequest(http.MethodGet, APIVersionPrefix+"/anything", http.NoBody)
		req.RemoteAddr = "127.0.0.1:40000"
		req.Header.Set("X-Forwarded-For", "198.51.100.10")
		req.Header.Set("Authorization", "Bearer "+plaintext)
		mw.ServeHTTP(httptest.NewRecorder(), req)
	})

	if got := logClientIP(records, "auth.unauthorized"); got != "198.51.100.10" {
		t.Errorf("auth.unauthorized client_ip = %q, want the forwarded client 198.51.100.10", got)
	}
}

func logClientIP(records []map[string]any, event string) string {
	for _, r := range records {
		if r["event"] == event {
			ip, _ := r["client_ip"].(string)
			return ip
		}
	}
	return ""
}
