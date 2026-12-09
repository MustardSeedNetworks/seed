package api

import (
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
