package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	api "github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/testutil"
)

// refreshTokenTestCase defines a test case for token refresh.
type refreshTokenTestCase struct {
	name           string
	setupCookie    bool
	cookieValue    string
	expectedStatus int
	expectToken    bool
}

// prepareRefreshToken generates or returns the appropriate refresh token.
func prepareRefreshToken(t *testing.T, server *api.Server, tc refreshTokenTestCase) string {
	t.Helper()
	if tc.setupCookie && tc.cookieValue == "" {
		return server.TestSession(t, "admin").Refresh
	}
	return tc.cookieValue
}

// verifyTokenResponse checks the response contains valid token data.
func verifyTokenResponse(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	var resp api.LoginResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	if resp.Token == "" {
		t.Error("Expected token in response, got empty string")
	}
	if resp.Expires == 0 {
		t.Error("Expected expires in response, got 0")
	}

	verifyAccessCookie(t, w)
}

// verifyAccessCookie checks that a valid access cookie was set.
func verifyAccessCookie(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	cookies := w.Result().Cookies()
	for _, cookie := range cookies {
		if cookie.Name == api.CookieAccess {
			if cookie.Value == "" {
				t.Error("Access token cookie has empty value")
			}
			if !cookie.HttpOnly {
				t.Error("Access token cookie should be HttpOnly")
			}
			return
		}
	}
	t.Error("Expected access token cookie in response")
}

// TestHandleRefreshToken tests the token refresh endpoint.
func TestHandleRefreshToken(t *testing.T) {
	tests := []refreshTokenTestCase{
		{
			name:           "successful refresh with valid token",
			setupCookie:    true,
			cookieValue:    "",
			expectedStatus: http.StatusOK,
			expectToken:    true,
		},
		{
			name:           "fails without refresh token cookie",
			setupCookie:    false,
			expectedStatus: http.StatusUnauthorized,
			expectToken:    false,
		},
		{
			name:           "fails with invalid refresh token",
			setupCookie:    true,
			cookieValue:    "invalid-token",
			expectedStatus: http.StatusUnauthorized,
			expectToken:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := api.NewTestServer()
			defer server.Close()
			refreshToken := prepareRefreshToken(t, server, tt)

			req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", http.NoBody)
			if tt.setupCookie {
				req.AddCookie(&http.Cookie{
					Name:  api.CookieRefresh,
					Value: refreshToken,
				})
			}

			w := httptest.NewRecorder()
			server.HandleRefreshToken(w, req)

			if w.Code != tt.expectedStatus {
				t.Errorf("Expected status %d, got %d", tt.expectedStatus, w.Code)
			}

			if tt.expectToken {
				verifyTokenResponse(t, w)
			}
		})
	}
}

// TestHandleLogout tests the logout endpoint.
func TestHandleLogout(t *testing.T) {
	server := api.NewTestServer()
	defer server.Close()

	// Create authenticated request
	token := server.TestAccessToken(t, "admin")

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", http.NoBody)
	req.Header.Set("Authorization", "Bearer "+token)

	w := httptest.NewRecorder()
	server.HandleLogout(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
	}

	// Verify cookies were cleared
	cookies := w.Result().Cookies()
	for _, cookie := range cookies {
		if cookie.Name == api.CookieAccess || cookie.Name == api.CookieRefresh {
			if cookie.MaxAge != -1 {
				t.Errorf("Expected cookie %s to have MaxAge -1, got %d", cookie.Name, cookie.MaxAge)
			}
			if !cookie.Expires.Before(time.Now()) {
				t.Errorf("Expected cookie %s to be expired", cookie.Name)
			}
		}
	}

	// Verify JSON response
	var resp map[string]string
	if decodeErr := json.NewDecoder(w.Body).Decode(&resp); decodeErr != nil {
		t.Fatalf("Failed to decode response: %v", decodeErr)
	}

	if resp["status"] != "logged out" {
		t.Errorf("Expected status 'logged out', got '%s'", resp["status"])
	}
}

// TestHandleSetupComplete tests the setup completion endpoint.
func TestHandleSetupComplete(t *testing.T) {
	tests := []struct {
		name           string
		password       string
		expectedStatus int
		expectError    bool
	}{
		{
			name:           "valid strong password",
			password:       "MySecure123!Pass",
			expectedStatus: http.StatusOK,
			expectError:    false,
		},
		{
			name:           "weak password - too short",
			password:       "Short1!",
			expectedStatus: http.StatusBadRequest,
			expectError:    true,
		},
		{
			// NIST 800-63B: no composition rule, so a long lower-case
			// passphrase is accepted on its score.
			name:           "passphrase without character classes",
			password:       "quokka lantern orbit marmalade thistle",
			expectedStatus: http.StatusOK,
			expectError:    false,
		},
		{
			name:           "character classes do not rescue a guessable password",
			password:       "Password1234!",
			expectedStatus: http.StatusBadRequest,
			expectError:    true,
		},
		{
			name:           "empty password",
			password:       "",
			expectedStatus: http.StatusBadRequest,
			expectError:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Create test server with config that needs setup (using setup mode placeholder)
			defaults := testutil.GetTestDefaults()
			cfg := testutil.NewConfigBuilder().
				WithAuth(defaults.Auth.Username, auth.SetupModePlaceholder).
				Build()

			server := api.NewTestServerWithConfig(cfg)

			setupToken := api.IssueSetupToken(t, server)

			// Create request
			reqBody := api.SetupCompleteRequest{
				Username:   "admin",
				Password:   tt.password,
				SetupToken: setupToken,
			}
			body, _ := json.Marshal(reqBody)
			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/setup/complete",
				bytes.NewReader(body),
			)
			req.Header.Set("Content-Type", "application/json")

			w := httptest.NewRecorder()
			server.HandleSetupComplete(w, req)

			if w.Code != tt.expectedStatus {
				t.Errorf("Expected status %d, got %d. Response: %s",
					tt.expectedStatus, w.Code, w.Body.String())
			}

			if !tt.expectError && w.Code == http.StatusOK {
				var resp api.SetupCompleteResponse
				dec := json.NewDecoder(w.Body)
				dec.DisallowUnknownFields()
				if err := dec.Decode(&resp); err != nil {
					t.Fatalf("Failed to decode response: %v", err)
				}
				if resp.Status != "success" {
					t.Errorf("Expected status 'success', got '%s'", resp.Status)
				}
			}
		})
	}
}

// A setup whose config cannot be saved answers the standard error body, which
// is what the setup wizard reads its message and the code from.
func TestHandleSetupCompleteSaveFailure(t *testing.T) {
	defaults := testutil.GetTestDefaults()
	cfg := testutil.NewConfigBuilder().
		WithAuth(defaults.Auth.Username, auth.SetupModePlaceholder).
		Build()
	server := api.NewTestServerWithConfig(cfg)
	notADir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notADir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	server.SetConfigPath(filepath.Join(notADir, "config.yaml"))

	setupToken := api.IssueSetupToken(t, server)
	body, _ := json.Marshal(
		api.SetupCompleteRequest{Username: "admin", Password: "MySecure123!Pass", SetupToken: setupToken},
	)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/setup/complete", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	server.HandleSetupComplete(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500 (body %s)", w.Code, w.Body.String())
	}
	var resp apierr.Body
	dec := json.NewDecoder(w.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Code != apierr.Internal || resp.Message == "" {
		t.Errorf("error body = %+v, want code %s and a message", resp, apierr.Internal)
	}
}

// setupStatusTestCase defines a test case for setup status endpoint.
type setupStatusTestCase struct {
	name           string
	useDefaultHash bool
	expectSetup    bool
}

// buildSetupStatusConfig creates the appropriate config for a setup status test case.
func buildSetupStatusConfig(tc setupStatusTestCase) *config.Config {
	defaults := testutil.GetTestDefaults()
	if tc.useDefaultHash {
		// Use setup mode placeholder (indicates first-boot setup needed)
		return testutil.NewConfigBuilder().
			WithAuth(defaults.Auth.Username, auth.SetupModePlaceholder).
			Build()
	}
	// Use testutil default hash (custom password)
	return testutil.NewConfigBuilder().Build()
}

// verifySetupStatusResponse validates the setup status response.
func verifySetupStatusResponse(t *testing.T, w *httptest.ResponseRecorder, expectSetup bool) {
	t.Helper()

	if w.Code != http.StatusOK {
		t.Errorf("Expected status %d, got %d", http.StatusOK, w.Code)
	}

	var resp api.SetupStatusResponse
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	if resp.NeedsSetup != expectSetup {
		t.Errorf("Expected needsSetup=%v, got %v", expectSetup, resp.NeedsSetup)
	}

	verifySuggestedPassword(t, resp.SuggestedPassword, expectSetup)
}

// verifySuggestedPassword checks the suggested password field based on setup state.
func verifySuggestedPassword(t *testing.T, suggestedPassword string, expectSetup bool) {
	t.Helper()

	hasSuggestion := suggestedPassword != ""
	if expectSetup && !hasSuggestion {
		t.Error("Expected suggested password when setup is needed")
	}
	if !expectSetup && hasSuggestion {
		t.Error("Expected no suggested password when setup is complete")
	}
}

// TestHandleSetupStatus tests the setup status endpoint.
func TestHandleSetupStatus(t *testing.T) {
	tests := []setupStatusTestCase{
		{
			name:           "needs setup with default password",
			useDefaultHash: true,
			expectSetup:    true,
		},
		{
			name:           "setup complete with custom password",
			useDefaultHash: false,
			expectSetup:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := buildSetupStatusConfig(tt)
			server := api.NewTestServerWithConfig(cfg)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/setup/status", http.NoBody)
			w := httptest.NewRecorder()

			server.HandleSetupStatus(w, req)

			verifySetupStatusResponse(t, w, tt.expectSetup)
		})
	}
}

// TestRefreshToken_MissingCookieDoesNotChargeLoginBudget is the #2178
// regression test. Refresh shares login's per-IP bucket (#1224), and having no
// refresh cookie is the normal state of any unauthenticated page load -- not a
// credential-guessing attempt. Charging it meant ordinary browsing drained the
// login budget: in E2E every worker shares 127.0.0.1, so roughly three tests'
// worth of absent-cookie refreshes locked the next login out with a 429, which
// is what made auth-complete.spec.ts flaky on the heaviest shard.
//
// Ten attempts against a limit of five: if these were charged, the sixth would
// be a 429.
func TestRefreshToken_MissingCookieDoesNotChargeLoginBudget(t *testing.T) {
	server := api.NewTestServer()
	defer server.Close()

	const attempts = 10
	for i := range attempts {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", http.NoBody)
		w := httptest.NewRecorder()
		server.HandleRefreshToken(w, req)

		if w.Code == http.StatusTooManyRequests {
			t.Fatalf("attempt %d: an absent refresh cookie consumed the login budget "+
				"(got 429); unauthenticated page loads must not lock out login", i+1)
		}
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i+1, w.Code)
		}
	}
}

// TestRefreshToken_RateLimited pins both halves of #1224 as it stands: a
// refused refresh token is not charged to the login budget (it is 32 random
// bytes, and the refusals that happen are sessions that ended normally), but
// refresh still answers 429 from an address failed sign-ins have blocked.
func TestRefreshToken_RateLimited(t *testing.T) {
	server := api.NewTestServer()
	defer server.Close()

	refresh := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", http.NoBody)
		req.AddCookie(&http.Cookie{Name: api.CookieRefresh, Value: "invalid-token"})
		w := httptest.NewRecorder()
		server.HandleRefreshToken(w, req)
		return w
	}
	for i := range 10 {
		if w := refresh(); w.Code != http.StatusUnauthorized {
			t.Fatalf("refused refresh %d: status %d, want 401 and no charge to the login budget", i+1, w.Code)
		}
	}

	handler := server.Handler()
	for range 5 {
		body, _ := json.Marshal(api.LoginRequest{Username: "admin", Password: "not the password"})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		handler.ServeHTTP(httptest.NewRecorder(), req)
	}
	w := refresh()
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("refresh from a blocked address: status %d, want 429", w.Code)
	}
	if w.Header().Get("Retry-After") == "" {
		t.Error("429 response missing Retry-After header")
	}
}
