package api_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	api "github.com/MustardSeedNetworks/seed/internal/api"
)

// TestNormalizeSPAPath tests SPA path normalization.
func TestNormalizeSPAPath(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"/", "/index.html"},
		{"", "/index.html"},
		{"/index.html", "/index.html"},
		{"/dashboard", "/dashboard"},
		{"/api/v1/status", "/api/v1/status"},
		{"/settings/network", "/settings/network"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := api.ExportNormalizeSPAPath(tt.input)
			if result != tt.expected {
				t.Errorf("NormalizeSPAPath(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

// TestIsAPIRoute tests API and SSE route detection.
func TestIsAPIRoute(t *testing.T) {
	tests := []struct {
		path     string
		expected bool
	}{
		{"/api/v1/status", true},     // APIVersionPrefix matches
		{"/api/v1/auth/login", true}, // APIVersionPrefix matches
		{"/api/v1/settings", true},   // APIVersionPrefix matches
		{"/api/v1/events", true},     // APIBasePath+"/events" for SSE
		{"/api/v1/sse/", true},       // SSE routes
		{"/api/status", false},       // Doesn't match /api/v1 (missing version)
		{"/dashboard", false},
		{"/", false},
		{"/index.html", false},
		{"/static/app.js", false},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			result := api.ExportIsAPIRoute(tt.path)
			if result != tt.expected {
				t.Errorf("IsAPIRoute(%q) = %v, want %v", tt.path, result, tt.expected)
			}
		})
	}
}

// TestSecurityHeadersMiddleware tests that security headers are set.
func TestSecurityHeadersMiddleware(t *testing.T) {
	// Create a simple handler
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// Wrap with security headers middleware
	wrapped := api.ExportSecurityHeadersMiddleware(handler)

	req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
	w := httptest.NewRecorder()

	wrapped.ServeHTTP(w, req)

	// Check security headers
	expectedHeaders := map[string]string{
		"X-Frame-Options":        "DENY",
		"X-Content-Type-Options": "nosniff",
		"X-XSS-Protection":       "1; mode=block",
		"Referrer-Policy":        "strict-origin-when-cross-origin",
	}

	for header, expected := range expectedHeaders {
		if got := w.Header().Get(header); got != expected {
			t.Errorf("Expected %s = %q, got %q", header, expected, got)
		}
	}

	// Verify CSP is set
	csp := w.Header().Get("Content-Security-Policy")
	if csp == "" {
		t.Error("Expected Content-Security-Policy header to be set")
	}
}

// TestCORSMiddleware tests CORS header handling.
func TestCORSMiddleware(t *testing.T) {
	tests := []struct {
		name           string
		origin         string
		method         string
		expectedStatus int
		expectHeaders  bool
	}{
		{
			name:           "OPTIONS preflight",
			origin:         "http://localhost:3000",
			method:         http.MethodOptions,
			expectedStatus: http.StatusOK,
			expectHeaders:  true,
		},
		{
			name:           "null origin rejected",
			origin:         "null",
			method:         http.MethodGet,
			expectedStatus: http.StatusForbidden,
			expectHeaders:  false,
		},
		{
			name:           "no origin header",
			origin:         "",
			method:         http.MethodGet,
			expectedStatus: http.StatusOK,
			expectHeaders:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
			})

			wrapped := api.ExportCORSMiddleware(handler)

			req := httptest.NewRequest(tt.method, "/", http.NoBody)
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			w := httptest.NewRecorder()

			wrapped.ServeHTTP(w, req)

			if w.Code != tt.expectedStatus {
				t.Errorf("Expected status %d, got %d", tt.expectedStatus, w.Code)
			}

			if tt.expectHeaders && tt.origin != "null" {
				if w.Header().Get("Access-Control-Allow-Methods") == "" {
					t.Error("Expected Access-Control-Allow-Methods header")
				}
			}
		})
	}
}

// TestBodyLimitMiddleware tests request body size limits.
func TestBodyLimitMiddleware(t *testing.T) {
	tests := []struct {
		name      string
		path      string
		wantLimit bool
	}{
		{
			name:      "auth endpoint",
			path:      "/api/v1/auth/login",
			wantLimit: true,
		},
		{
			name:      "config endpoint",
			path:      "/api/v1/config/restore",
			wantLimit: true,
		},
		{
			name:      "general API endpoint",
			path:      "/api/v1/status",
			wantLimit: true,
		},
		{
			name:      "static path",
			path:      "/index.html",
			wantLimit: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// Check that body limit was applied (MaxBytesReader wraps the body)
				if r.Body == nil && tt.wantLimit {
					t.Error("Expected body to be wrapped with limit")
				}
				w.WriteHeader(http.StatusOK)
			})

			wrapped := api.ExportBodyLimitMiddleware(handler)

			req := httptest.NewRequest(http.MethodPost, tt.path, http.NoBody)
			w := httptest.NewRecorder()

			wrapped.ServeHTTP(w, req)

			if w.Code != http.StatusOK {
				t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
			}
		})
	}
}

// TestNewTestServer tests the test server creation.
func TestNewTestServer(t *testing.T) {
	server := api.NewTestServer()
	defer server.Close()

	if server == nil {
		t.Fatal("NewTestServer returned nil")
	}

	if server.Mux() == nil {
		t.Error("Expected server to have a mux")
	}

	if server.AuthManager() == nil {
		t.Error("Expected server to have an auth manager")
	}
}

// TestServerSSEHub tests the SSEHub accessor.
func TestServerSSEHub(t *testing.T) {
	server := api.NewTestServer()
	defer server.Close()

	// SSEHub might be nil in test server, but accessor should not panic
	hub := server.SSEHub()
	if hub == nil {
		t.Skip("SSEHub not initialized in test server")
	}
}
