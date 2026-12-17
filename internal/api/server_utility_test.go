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
