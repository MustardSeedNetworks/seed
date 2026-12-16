package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"
	"github.com/MustardSeedNetworks/foundation/pkg/csrf"
)

// TestTransportCORS pins seed's cross-origin policy over foundation's guard:
// only listed origins are admitted, a private-network or loopback page is not
// admitted by default, and the daemon's own origin is not cross-origin.
func TestTransportCORS(t *testing.T) {
	const listed = "https://seed.example.com"
	tests := []corsCase{
		{name: "no origin", wantStatus: http.StatusOK},
		{name: "same origin", origin: "https://example.com", wantStatus: http.StatusOK},
		{name: "listed origin", origin: listed, wantStatus: http.StatusOK, wantAllow: listed},
		{
			name: "listed origin preflight", origin: listed, preflight: true,
			wantStatus: http.StatusNoContent, wantAllow: listed,
		},
		{name: "unlisted origin", origin: "https://evil.example", wantStatus: http.StatusForbidden},
		{name: "private network origin", origin: "http://192.168.1.50:3000", wantStatus: http.StatusForbidden},
		{name: "loopback dev server", origin: "http://localhost:3000", wantStatus: http.StatusForbidden},
		{name: "null origin", origin: "null", wantStatus: http.StatusForbidden},
	}
	transport, err := newTransport([]string{listed})
	if err != nil {
		t.Fatalf("newTransport: %v", err)
	}
	h := transport(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { checkCORS(t, h, tt) })
	}
}

type corsCase struct {
	name       string
	origin     string
	preflight  bool
	wantStatus int
	wantAllow  string
}

func checkCORS(t *testing.T, h http.Handler, tt corsCase) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "https://example.com/api/v1/settings", http.NoBody)
	if tt.preflight {
		req.Method = http.MethodOptions
		req.Header.Set("Access-Control-Request-Method", http.MethodPost)
	}
	if tt.origin != "" {
		req.Header.Set("Origin", tt.origin)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != tt.wantStatus {
		t.Fatalf("status = %d, want %d: %s", w.Code, tt.wantStatus, w.Body.String())
	}
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != tt.wantAllow {
		t.Errorf("Allow-Origin = %q, want %q", got, tt.wantAllow)
	}
	if tt.wantAllow != "" && w.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Error("an admitted origin must be allowed credentials")
	}
	allowed := w.Header().Get("Access-Control-Allow-Headers")
	if tt.preflight && (!strings.Contains(allowed, csrf.HeaderName) || !strings.Contains(allowed, stepUpHeader)) {
		t.Errorf("preflight does not admit the CSRF and step-up headers: %q", allowed)
	}
	if w.Code == http.StatusForbidden && !strings.Contains(w.Body.String(), string(apierr.PermissionDenied)) {
		t.Errorf("refusal is not the fleet error shape: %s", w.Body.String())
	}
}

// TestTransportRefusesBadOrigins: a configured origin that can never match, or
// that would admit every page, stops the daemon at startup.
func TestTransportRefusesBadOrigins(t *testing.T) {
	for _, origin := range []string{"*", "null", "https://Seed.example.com", "https://seed.example.com/", "seed.example.com"} {
		if _, err := newTransport([]string{origin}); err == nil {
			t.Errorf("newTransport(%q) = nil error, want a refusal", origin)
		}
	}
}

// TestTransportSecurityHeaders: every response carries seed's CSP and the
// fleet hardening headers; HSTS only over TLS.
func TestTransportSecurityHeaders(t *testing.T) {
	transport, err := newTransport(nil)
	if err != nil {
		t.Fatalf("newTransport: %v", err)
	}
	h := transport(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", http.NoBody))
	want := map[string]string{
		"Content-Security-Policy":   contentSecurityPolicy,
		"X-Content-Type-Options":    "nosniff",
		"X-Frame-Options":           "DENY",
		"Referrer-Policy":           "no-referrer",
		"Strict-Transport-Security": "",
	}
	for header, value := range want {
		if got := w.Header().Get(header); got != value {
			t.Errorf("%s = %q, want %q", header, got, value)
		}
	}
	if !strings.Contains(contentSecurityPolicy, "connect-src 'self' ws: wss:") {
		t.Error("the CSP must admit the live-update socket")
	}
}
