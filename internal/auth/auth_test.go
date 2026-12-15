package auth_test

// Test suite validates password hashing, JWT issuance/verification, and middleware behavior.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/csrf"
	fndpw "github.com/MustardSeedNetworks/foundation/pkg/password"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/testutil"
)

// assertAuthError is a test helper that verifies authentication failed as expected.
func assertAuthError(t *testing.T, err, wantErr error, token string) {
	t.Helper()
	if !errors.Is(err, wantErr) {
		t.Errorf("expected error %v, got %v", wantErr, err)
	}
	if token != "" {
		t.Error("expected empty token on error")
	}
}

// assertAuthSuccess is a test helper that verifies authentication succeeded.
func assertAuthSuccess(t *testing.T, err error, token string) {
	t.Helper()
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
	if token == "" {
		t.Error("expected token, got empty string")
	}
}

func TestNewManager(t *testing.T) {
	defaults := testutil.GetTestDefaults()
	m := auth.NewManager(
		defaults.Auth.JWTSecret,
		defaults.Auth.Username,
		defaults.Auth.PasswordHash,
	)
	if m == nil {
		t.Fatal("NewManager returned nil")
	}

	if m.ManagerUsername() != defaults.Auth.Username {
		t.Errorf("expected username %s, got %s", defaults.Auth.Username, m.ManagerUsername())
	}
}

func TestNewManagerWithEmptySecret(t *testing.T) {
	defaults := testutil.GetTestDefaults()
	m := auth.NewManager("", defaults.Auth.Username, defaults.Auth.PasswordHash)
	if m == nil {
		t.Fatal("NewManager returned nil")
	}

	if len(m.ManagerJWTSecret()) == 0 {
		t.Error("expected generated JWT secret, got empty")
	}
}

func TestAuthenticate(t *testing.T) {
	defaults := testutil.GetTestDefaults()
	m := auth.NewManager(
		defaults.Auth.JWTSecret,
		defaults.Auth.Username,
		defaults.Auth.PasswordHash,
	)

	tests := []struct {
		name     string
		username string
		password string
		wantErr  error
	}{
		{
			name:     "valid credentials",
			username: defaults.Auth.Username,
			password: defaults.Auth.Password,
			wantErr:  nil,
		},
		{
			name:     "wrong username",
			username: "wronguser",
			password: defaults.Auth.Password,
			wantErr:  auth.ErrInvalidCredentials,
		},
		{
			name:     "wrong password",
			username: defaults.Auth.Username,
			password: "wrongpassword",
			wantErr:  auth.ErrInvalidCredentials,
		},
		{
			name:     "empty username",
			username: "",
			password: defaults.Auth.Password,
			wantErr:  auth.ErrInvalidCredentials,
		},
		{
			name:     "empty password",
			username: defaults.Auth.Username,
			password: "",
			wantErr:  auth.ErrInvalidCredentials,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			token, err := m.Authenticate(ctx, tt.username, tt.password)

			// Handle expected error case
			if tt.wantErr != nil {
				assertAuthError(t, err, tt.wantErr, token)
				return
			}

			// Handle expected success case
			assertAuthSuccess(t, err, token)
		})
	}
}

func TestValidateToken(t *testing.T) {
	defaults := testutil.GetTestDefaults()
	m := auth.NewManager(
		defaults.Auth.JWTSecret,
		defaults.Auth.Username,
		defaults.Auth.PasswordHash,
	)
	ctx := context.Background()

	// Generate valid token
	token, err := m.Authenticate(ctx, defaults.Auth.Username, defaults.Auth.Password)
	if err != nil {
		t.Fatalf("failed to authenticate: %v", err)
	}

	// Validate token
	claims, err := m.ValidateToken(ctx, token)
	if err != nil {
		t.Fatalf("failed to validate token: %v", err)
	}

	if claims.Username != defaults.Auth.Username {
		t.Errorf("expected username %s, got %s", defaults.Auth.Username, claims.Username)
	}
}

func TestValidateInvalidToken(t *testing.T) {
	defaults := testutil.GetTestDefaults()
	m := auth.NewManager(
		defaults.Auth.JWTSecret,
		defaults.Auth.Username,
		defaults.Auth.PasswordHash,
	)

	tests := []struct {
		name    string
		token   string
		wantErr error
	}{
		{
			name:    "empty token",
			token:   "",
			wantErr: auth.ErrInvalidToken,
		},
		{
			name:    "malformed token",
			token:   "not.a.valid.token",
			wantErr: auth.ErrInvalidToken,
		},
		{
			name:    "wrong secret token",
			token:   "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VybmFtZSI6ImFkbWluIiwiZXhwIjoxOTk5OTk5OTk5fQ.invalid",
			wantErr: auth.ErrInvalidToken,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			claims, err := m.ValidateToken(ctx, tt.token)

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("expected error %v, got %v", tt.wantErr, err)
			}
			if claims != nil {
				t.Error("expected nil claims on error")
			}
		})
	}
}

func TestValidateExpiredToken(t *testing.T) {
	defaults := testutil.GetTestDefaults()
	m := auth.NewManager(
		defaults.Auth.JWTSecret,
		defaults.Auth.Username,
		defaults.Auth.PasswordHash,
	)
	ctx := context.Background()

	token, err := m.MintTokenForTest(ctx, defaults.Auth.Username, "access", -time.Minute)
	if err != nil {
		t.Fatalf("failed to mint expired token: %v", err)
	}

	_, err = m.ValidateToken(ctx, token)
	if !errors.Is(err, auth.ErrTokenExpired) {
		t.Errorf("expected ErrTokenExpired, got %v", err)
	}
}

func TestMiddleware(t *testing.T) {
	defaults := testutil.GetTestDefaults()
	m := auth.NewManager(
		defaults.Auth.JWTSecret,
		defaults.Auth.Username,
		defaults.Auth.PasswordHash,
	)
	ctx := context.Background()

	// Get a valid token
	token, err := m.Authenticate(ctx, defaults.Auth.Username, defaults.Auth.Password)
	if err != nil {
		t.Fatalf("failed to authenticate: %v", err)
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	middleware := m.Middleware(handler)

	tests := []struct {
		name           string
		path           string
		authHeader     string
		expectedStatus int
	}{
		{
			name:           "valid token",
			path:           "/api/test",
			authHeader:     "Bearer " + token,
			expectedStatus: http.StatusOK,
		},
		{
			name:           "missing auth header",
			path:           "/api/test",
			authHeader:     "",
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "invalid auth format",
			path:           "/api/test",
			authHeader:     "InvalidFormat",
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "invalid token",
			path:           "/api/test",
			authHeader:     "Bearer invalid.token.here",
			expectedStatus: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, http.NoBody)
			if tt.authHeader != "" {
				req.Header.Set("Authorization", tt.authHeader)
			}

			rec := httptest.NewRecorder()
			middleware.ServeHTTP(rec, req)

			if rec.Code != tt.expectedStatus {
				t.Errorf("expected status %d, got %d", tt.expectedStatus, rec.Code)
			}
		})
	}
}

func TestIsDefaultPasswordHash(t *testing.T) {
	secureHash, err := fndpw.Hash("quokka lantern orbit marmalade thistle")
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}
	tests := []struct {
		name string
		hash string
		want bool
	}{
		{"empty hash is unclaimed", "", true},
		{"setup placeholder is unclaimed", auth.SetupModePlaceholder, true},
		{"a real hash is claimed", secureHash, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := auth.IsDefaultPasswordHash(tt.hash); got != tt.want {
				t.Errorf("IsDefaultPasswordHash = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestGenerateJWTSecret(t *testing.T) {
	secret1 := auth.GenerateJWTSecret()
	secret2 := auth.GenerateJWTSecret()

	if secret1 == "" {
		t.Error("JWT secret should not be empty")
	}

	if secret1 == secret2 {
		t.Error("two generated JWT secrets should not be identical")
	}

	// Should be base64 encoded and reasonably long
	if len(secret1) < 32 {
		t.Errorf("JWT secret seems too short: %d characters", len(secret1))
	}
}

func TestUpdatePasswordHash(t *testing.T) {
	defaults := testutil.GetTestDefaults()
	m := auth.NewManager(
		defaults.Auth.JWTSecret,
		defaults.Auth.Username,
		defaults.Auth.PasswordHash,
	)
	ctx := context.Background()

	// Generate a token before password change
	token, err := m.Authenticate(ctx, defaults.Auth.Username, defaults.Auth.Password)
	if err != nil {
		t.Fatalf("failed to authenticate: %v", err)
	}

	// Verify token is valid
	_, err = m.ValidateToken(ctx, token)
	if err != nil {
		t.Fatalf("token should be valid before password change: %v", err)
	}

	// Update password hash
	newHash, _ := fndpw.Hash("newpassword")
	m.UpdatePasswordHash(ctx, newHash)

	// Old token should now be invalid (token version incremented)
	_, err = m.ValidateToken(ctx, token)
	if !errors.Is(err, auth.ErrInvalidToken) {
		t.Errorf("expected ErrInvalidToken after password change, got %v", err)
	}
}

func TestGenerateAccessToken(t *testing.T) {
	defaults := testutil.GetTestDefaults()
	m := auth.NewManager(
		defaults.Auth.JWTSecret,
		defaults.Auth.Username,
		defaults.Auth.PasswordHash,
	)
	ctx := context.Background()

	token, err := m.GenerateAccessToken(ctx, defaults.Auth.Username)
	if err != nil {
		t.Fatalf("failed to generate access token: %v", err)
	}

	if token == "" {
		t.Error("expected non-empty access token")
	}

	claims, err := m.ValidateToken(ctx, token)
	if err != nil {
		t.Fatalf("failed to validate access token: %v", err)
	}

	if claims.TokenType != "access" {
		t.Errorf("expected token type 'access', got %q", claims.TokenType)
	}
}

func TestGenerateRefreshToken(t *testing.T) {
	defaults := testutil.GetTestDefaults()
	m := auth.NewManager(
		defaults.Auth.JWTSecret,
		defaults.Auth.Username,
		defaults.Auth.PasswordHash,
	)
	ctx := context.Background()

	token, err := m.GenerateRefreshToken(ctx, defaults.Auth.Username)
	if err != nil {
		t.Fatalf("failed to generate refresh token: %v", err)
	}

	if token == "" {
		t.Error("expected non-empty refresh token")
	}

	claims, err := m.ValidateRefreshToken(ctx, token)
	if err != nil {
		t.Fatalf("failed to validate refresh token: %v", err)
	}

	if claims.TokenType != "refresh" {
		t.Errorf("expected token type 'refresh', got %q", claims.TokenType)
	}
}

func TestValidateRefreshToken(t *testing.T) {
	defaults := testutil.GetTestDefaults()
	m := auth.NewManager(
		defaults.Auth.JWTSecret,
		defaults.Auth.Username,
		defaults.Auth.PasswordHash,
	)
	ctx := context.Background()

	// Generate a refresh token
	refreshToken, err := m.GenerateRefreshToken(ctx, defaults.Auth.Username)
	if err != nil {
		t.Fatalf("failed to generate refresh token: %v", err)
	}

	// Validate as refresh token - should succeed
	claims, err := m.ValidateRefreshToken(ctx, refreshToken)
	if err != nil {
		t.Fatalf("failed to validate refresh token: %v", err)
	}
	if claims.Username != defaults.Auth.Username {
		t.Errorf("expected username %s, got %s", defaults.Auth.Username, claims.Username)
	}

	// Try to validate an access token as refresh token - should fail
	accessToken, err := m.GenerateAccessToken(ctx, defaults.Auth.Username)
	if err != nil {
		t.Fatalf("failed to generate access token: %v", err)
	}

	_, err = m.ValidateRefreshToken(ctx, accessToken)
	if !errors.Is(err, auth.ErrInvalidToken) {
		t.Errorf("expected ErrInvalidToken for access token, got %v", err)
	}
}

func TestRefreshAccessToken(t *testing.T) {
	defaults := testutil.GetTestDefaults()
	m := auth.NewManager(
		defaults.Auth.JWTSecret,
		defaults.Auth.Username,
		defaults.Auth.PasswordHash,
	)
	ctx := context.Background()

	// Generate a refresh token
	refreshToken, err := m.GenerateRefreshToken(ctx, defaults.Auth.Username)
	if err != nil {
		t.Fatalf("failed to generate refresh token: %v", err)
	}

	// Use refresh token to get new access token
	newAccessToken, err := m.RefreshAccessToken(ctx, refreshToken)
	if err != nil {
		t.Fatalf("failed to refresh access token: %v", err)
	}

	// Validate the new access token
	claims, err := m.ValidateToken(ctx, newAccessToken)
	if err != nil {
		t.Fatalf("failed to validate new access token: %v", err)
	}

	if claims.TokenType != "access" {
		t.Errorf("expected token type 'access', got %q", claims.TokenType)
	}
	if claims.Username != defaults.Auth.Username {
		t.Errorf("expected username %s, got %s", defaults.Auth.Username, claims.Username)
	}

	// Try with invalid refresh token
	_, err = m.RefreshAccessToken(ctx, "invalid.token.here")
	if err == nil {
		t.Error("expected error for invalid refresh token")
	}

	// Try with access token (not refresh token)
	accessToken, _ := m.GenerateAccessToken(ctx, defaults.Auth.Username)
	_, err = m.RefreshAccessToken(ctx, accessToken)
	if !errors.Is(err, auth.ErrInvalidToken) {
		t.Errorf("expected ErrInvalidToken for access token, got %v", err)
	}
}

func TestExtractTokenFromSubprotocol(t *testing.T) {
	tests := []struct {
		name     string
		protocol string
		expected string
	}{
		{
			name:     "access_token format",
			protocol: "access_token, mytoken123",
			expected: "mytoken123",
		},
		{
			name:     "bearer format",
			protocol: "bearer, mytoken456",
			expected: "mytoken456",
		},
		{
			name:     "single token fallback",
			protocol: "mytoken789",
			expected: "mytoken789",
		},
		{
			name:     "empty string",
			protocol: "",
			expected: "",
		},
		{
			name:     "access_token at end without token",
			protocol: "something, access_token",
			expected: "",
		},
		{
			name:     "multiple protocols with access_token",
			protocol: "other, access_token, mytoken",
			expected: "mytoken",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := auth.ExportExtractTokenFromSubprotocol(tt.protocol)
			if result != tt.expected {
				t.Errorf(
					"ExtractTokenFromSubprotocol(%q) = %q, want %q",
					tt.protocol,
					result,
					tt.expected,
				)
			}
		})
	}
}

func TestMiddlewareWithCookie(t *testing.T) {
	defaults := testutil.GetTestDefaults()
	m := auth.NewManager(
		defaults.Auth.JWTSecret,
		defaults.Auth.Username,
		defaults.Auth.PasswordHash,
	)
	ctx := context.Background()

	// Get a valid token
	token, err := m.Authenticate(ctx, defaults.Auth.Username, defaults.Auth.Password)
	if err != nil {
		t.Fatalf("failed to authenticate: %v", err)
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The identity rides the context, not a caller-writable header (#2632).
		if got := auth.UsernameFromContext(r.Context()); got != defaults.Auth.Username {
			t.Errorf("expected the context username to be %q, got %q",
				defaults.Auth.Username, got)
		}
		w.WriteHeader(http.StatusOK)
	})

	middleware := m.Middleware(handler)

	req := httptest.NewRequest(http.MethodGet, "/api/test", http.NoBody)
	req.AddCookie(&http.Cookie{Name: auth.CookieNameAccess, Value: token})

	rec := httptest.NewRecorder()
	middleware.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d, got %d", http.StatusOK, rec.Code)
	}
}

func TestMiddlewareExpiredToken(t *testing.T) {
	defaults := testutil.GetTestDefaults()
	m := auth.NewManager(
		defaults.Auth.JWTSecret,
		defaults.Auth.Username,
		defaults.Auth.PasswordHash,
	)
	ctx := context.Background()

	token, err := m.MintTokenForTest(ctx, defaults.Auth.Username, "access", -time.Minute)
	if err != nil {
		t.Fatalf("failed to mint expired token: %v", err)
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	middleware := m.Middleware(handler)

	req := httptest.NewRequest(http.MethodGet, "/api/test", http.NoBody)
	req.Header.Set("Authorization", "Bearer "+token)

	rec := httptest.NewRecorder()
	middleware.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected status %d for expired token, got %d", http.StatusUnauthorized, rec.Code)
	}

	// API returns JSON error responses
	body := rec.Body.String()
	if !strings.Contains(body, "Your session has expired.") {
		t.Errorf("expected body to contain the expiry message, got %q", body)
	}
}

func TestMiddlewareWebSocketAuth(t *testing.T) {
	defaults := testutil.GetTestDefaults()
	m := auth.NewManager(
		defaults.Auth.JWTSecret,
		defaults.Auth.Username,
		defaults.Auth.PasswordHash,
	)
	ctx := context.Background()

	token, err := m.Authenticate(ctx, defaults.Auth.Username, defaults.Auth.Password)
	if err != nil {
		t.Fatalf("failed to authenticate: %v", err)
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	middleware := m.Middleware(handler)

	// Test WebSocket with Sec-WebSocket-Protocol header
	req := httptest.NewRequest(http.MethodGet, "/ws/updates", http.NoBody)
	req.Header.Set("Sec-WebSocket-Protocol", "access_token, "+token)

	rec := httptest.NewRecorder()
	middleware.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status %d for WebSocket auth, got %d", http.StatusOK, rec.Code)
	}
}

// Cookie tests

func TestDefaultCookieConfig(t *testing.T) {
	config := auth.DefaultCookieConfig()

	if config.Domain != "" {
		t.Errorf("Domain should be empty by default, got %q", config.Domain)
	}
	if config.Path != "/" {
		t.Errorf("Path should be '/', got %q", config.Path)
	}
}

func TestSetAccessTokenCookie(t *testing.T) {
	rec := httptest.NewRecorder()
	config := auth.DefaultCookieConfig()

	auth.SetAccessTokenCookie(rec, "test-token", config)

	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected 1 cookie, got %d", len(cookies))
	}

	cookie := cookies[0]
	if cookie.Name != auth.CookieNameAccess {
		t.Errorf("expected cookie name %q, got %q", auth.CookieNameAccess, cookie.Name)
	}
	if cookie.Value != "test-token" {
		t.Errorf("expected cookie value 'test-token', got %q", cookie.Value)
	}
	if !cookie.HttpOnly {
		t.Error("cookie should be HttpOnly")
	}
	if !cookie.Secure {
		t.Error("cookie must be Secure (HTTPS-only, hardcoded)")
	}
	if cookie.SameSite != http.SameSiteStrictMode {
		t.Errorf("cookie SameSite must be StrictMode (hardcoded), got %v", cookie.SameSite)
	}
}

func TestSetRefreshTokenCookie(t *testing.T) {
	rec := httptest.NewRecorder()
	config := auth.DefaultCookieConfig()

	auth.SetRefreshTokenCookie(rec, "refresh-token", config)

	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected 1 cookie, got %d", len(cookies))
	}

	cookie := cookies[0]
	if cookie.Name != auth.CookieNameRefresh {
		t.Errorf("expected cookie name %q, got %q", auth.CookieNameRefresh, cookie.Name)
	}
	if cookie.Value != "refresh-token" {
		t.Errorf("expected cookie value 'refresh-token', got %q", cookie.Value)
	}
	if !cookie.HttpOnly {
		t.Error("cookie should be HttpOnly")
	}
}

func TestClearAuthCookies(t *testing.T) {
	rec := httptest.NewRecorder()
	config := auth.DefaultCookieConfig()

	auth.ClearAuthCookies(rec, config)

	cookies := rec.Result().Cookies()
	if len(cookies) != 2 {
		t.Fatalf("expected 2 cookies (access and refresh), got %d", len(cookies))
	}

	for _, cookie := range cookies {
		if cookie.MaxAge != -1 {
			t.Errorf("cookie %s should have MaxAge -1, got %d", cookie.Name, cookie.MaxAge)
		}
	}
}

func TestGetAccessTokenFromCookie(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
	req.AddCookie(&http.Cookie{Name: auth.CookieNameAccess, Value: "access-token-value"})

	token, err := auth.GetAccessTokenFromCookie(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if token != "access-token-value" {
		t.Errorf("expected 'access-token-value', got %q", token)
	}

	// Test missing cookie
	req2 := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
	_, err = auth.GetAccessTokenFromCookie(req2)
	if err == nil {
		t.Error("expected error for missing cookie")
	}
}

func TestGetRefreshTokenFromCookie(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
	req.AddCookie(&http.Cookie{Name: auth.CookieNameRefresh, Value: "refresh-token-value"})

	token, err := auth.GetRefreshTokenFromCookie(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if token != "refresh-token-value" {
		t.Errorf("expected 'refresh-token-value', got %q", token)
	}

	// Test missing cookie
	req2 := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
	_, err = auth.GetRefreshTokenFromCookie(req2)
	if err == nil {
		t.Error("expected error for missing cookie")
	}
}

func TestGetTokenFromRequest(t *testing.T) {
	tests := []struct {
		name           string
		setupRequest   func() *http.Request
		expectedToken  string
		expectedSource string
	}{
		{
			name: "from cookie",
			setupRequest: func() *http.Request {
				req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
				req.AddCookie(&http.Cookie{Name: auth.CookieNameAccess, Value: "cookie-token"})
				return req
			},
			expectedToken:  "cookie-token",
			expectedSource: "cookie",
		},
		{
			name: "from Authorization header",
			setupRequest: func() *http.Request {
				req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
				req.Header.Set("Authorization", "Bearer header-token")
				return req
			},
			expectedToken:  "header-token",
			expectedSource: "header",
		},
		{
			name: "from query parameter (disabled for security #706)",
			setupRequest: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "/?token=query-token", http.NoBody)
			},
			expectedToken:  "",
			expectedSource: "none",
		},
		{
			name: "no token",
			setupRequest: func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "/", http.NoBody)
			},
			expectedToken:  "",
			expectedSource: "none",
		},
		{
			name: "cookie takes precedence over header",
			setupRequest: func() *http.Request {
				req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
				req.AddCookie(&http.Cookie{Name: auth.CookieNameAccess, Value: "cookie-token"})
				req.Header.Set("Authorization", "Bearer header-token")
				return req
			},
			expectedToken:  "cookie-token",
			expectedSource: "cookie",
		},
		{
			name: "header takes precedence over query",
			setupRequest: func() *http.Request {
				req := httptest.NewRequest(http.MethodGet, "/?token=query-token", http.NoBody)
				req.Header.Set("Authorization", "Bearer header-token")
				return req
			},
			expectedToken:  "header-token",
			expectedSource: "header",
		},
		{
			name: "invalid Authorization header format (query disabled #706)",
			setupRequest: func() *http.Request {
				req := httptest.NewRequest(http.MethodGet, "/?token=query-token", http.NoBody)
				req.Header.Set("Authorization", "Basic base64encoded")
				return req
			},
			expectedToken:  "",
			expectedSource: "none",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := tt.setupRequest()
			token, source := auth.GetTokenFromRequest(req)
			if token != tt.expectedToken {
				t.Errorf("expected token %q, got %q", tt.expectedToken, token)
			}
			if source != tt.expectedSource {
				t.Errorf("expected source %q, got %q", tt.expectedSource, source)
			}
		})
	}
}

func TestTokenDurationConstants(t *testing.T) {
	if auth.AccessTokenDuration != 15*time.Minute {
		t.Errorf("AccessTokenDuration should be 15 minutes, got %v", auth.AccessTokenDuration)
	}
	if auth.RefreshTokenDuration != 7*24*time.Hour {
		t.Errorf("RefreshTokenDuration should be 7 days, got %v", auth.RefreshTokenDuration)
	}
}

func TestCookieNameConstants(t *testing.T) {
	if auth.CookieNameAccess != "seed_access" {
		t.Errorf("CookieNameAccess should be 'seed_access', got %q", auth.CookieNameAccess)
	}
	if auth.CookieNameRefresh != "seed_refresh" {
		t.Errorf("CookieNameRefresh should be 'seed_refresh', got %q", auth.CookieNameRefresh)
	}
}

// mockUserStore is a mock implementation of UserStore for testing.
type mockUserStore struct {
	passwords     map[string]string
	tokenVersions map[string]int
	clientIDs     map[string]string
	locked        map[string]bool
	successes     map[string]int
	failures      map[string]int
	updateErr     error
	clientErr     error
}

func newMockUserStore() *mockUserStore {
	return &mockUserStore{
		passwords:     make(map[string]string),
		tokenVersions: make(map[string]int),
		clientIDs:     make(map[string]string),
		locked:        make(map[string]bool),
		successes:     make(map[string]int),
		failures:      make(map[string]int),
	}
}

func (m *mockUserStore) GetPasswordHash(_ context.Context, username string) (string, error) {
	if hash, ok := m.passwords[username]; ok {
		return hash, nil
	}
	return "", auth.ErrInvalidCredentials
}

func (m *mockUserStore) GetTokenVersion(_ context.Context, username string) (int, error) {
	if v, ok := m.tokenVersions[username]; ok {
		return v, nil
	}
	return 0, nil
}

func (m *mockUserStore) GetClientID(_ context.Context, username string) (string, error) {
	if m.clientErr != nil {
		return "", m.clientErr
	}
	if c, ok := m.clientIDs[username]; ok {
		return c, nil
	}
	return auth.DefaultClientID, nil
}

func (m *mockUserStore) UpdatePassword(_ context.Context, username, hash string) error {
	if m.updateErr != nil {
		return m.updateErr
	}
	m.passwords[username] = hash
	return nil
}

func (m *mockUserStore) RecordLoginSuccess(_ context.Context, username string) error {
	m.successes[username]++
	return nil
}

func (m *mockUserStore) RecordLoginFailure(_ context.Context, username string) error {
	m.failures[username]++
	return nil
}

func (m *mockUserStore) IsLocked(_ context.Context, username string) (bool, error) {
	return m.locked[username], nil
}

func TestAuthenticateWithUserStore(t *testing.T) {
	defaults := testutil.GetTestDefaults()
	m := auth.NewManager(
		defaults.Auth.JWTSecret,
		defaults.Auth.Username,
		defaults.Auth.PasswordHash,
	)
	ctx := context.Background()

	store := newMockUserStore()
	// Add a user to the store
	hash, _ := fndpw.Hash("storepassword")
	store.passwords["storeuser"] = hash
	store.tokenVersions["storeuser"] = 1

	m.SetUserStore(store)

	// Should be able to authenticate with store user
	token, err := m.Authenticate(ctx, "storeuser", "storepassword")
	if err != nil {
		t.Errorf("expected successful auth with store user, got %v", err)
	}
	if token == "" {
		t.Error("expected token for store user")
	}
}

func TestAuthenticateWithLockedUser(t *testing.T) {
	defaults := testutil.GetTestDefaults()
	m := auth.NewManager(
		defaults.Auth.JWTSecret,
		defaults.Auth.Username,
		defaults.Auth.PasswordHash,
	)
	ctx := context.Background()

	store := newMockUserStore()
	hash, _ := fndpw.Hash("password")
	store.passwords["lockeduser"] = hash
	store.locked["lockeduser"] = true

	m.SetUserStore(store)

	// Should fail for locked user (returns ErrInvalidCredentials per security best practice)
	_, err := m.Authenticate(ctx, "lockeduser", "password")
	if !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Errorf("expected ErrInvalidCredentials for locked user, got %v", err)
	}
}

func TestUpdatePasswordHashForUser(t *testing.T) {
	defaults := testutil.GetTestDefaults()
	m := auth.NewManager(
		defaults.Auth.JWTSecret,
		defaults.Auth.Username,
		defaults.Auth.PasswordHash,
	)
	ctx := context.Background()

	t.Run("no UserStore configured", func(t *testing.T) {
		err := m.UpdatePasswordHashForUser(ctx, "testuser", "newhash")
		if err == nil {
			t.Error("expected error when UserStore not configured")
		}
	})

	t.Run("successful update", func(t *testing.T) {
		store := newMockUserStore()
		store.passwords["testuser"] = "oldhash"
		m.SetUserStore(store)

		err := m.UpdatePasswordHashForUser(ctx, "testuser", "newhash")
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}

		// Verify hash was updated
		if store.passwords["testuser"] != "newhash" {
			t.Error("password hash was not updated in store")
		}
	})
}

func TestGetSessionIDFromRequest(t *testing.T) {
	t.Run("no token returns empty", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/test", http.NoBody)
		sessionID := auth.GetSessionIDFromRequest(req)
		if sessionID != "" {
			t.Errorf("expected empty session ID, got %q", sessionID)
		}
	})

	// The session key is now sha256(bearer) (foundation's SessionKey), not the
	// raw JWT payload segment — fleet CSRF convergence. Both extraction paths
	// (header, cookie) must hash the same underlying token to the same key.
	t.Run("header token hashes to sha256 session key", func(t *testing.T) {
		bearer := "header.payload.signature"
		req := httptest.NewRequest(http.MethodGet, "/api/test", http.NoBody)
		req.Header.Set("Authorization", "Bearer "+bearer)

		sessionID := auth.GetSessionIDFromRequest(req)
		if sessionID != csrf.SessionKey(bearer) {
			t.Errorf("session ID = %q, want sha256(bearer) %q", sessionID, csrf.SessionKey(bearer))
		}
		if sessionID == "payload" {
			t.Error("session key must not be the raw JWT payload segment")
		}
	})

	t.Run("cookie token hashes to sha256 session key", func(t *testing.T) {
		cookieToken := "header.cookiepayload.signature"
		req := httptest.NewRequest(http.MethodGet, "/api/test", http.NoBody)
		req.AddCookie(&http.Cookie{
			Name:  auth.CookieNameAccess,
			Value: cookieToken,
		})

		sessionID := auth.GetSessionIDFromRequest(req)
		if sessionID != csrf.SessionKey(cookieToken) {
			t.Errorf("session ID = %q, want sha256(cookie) %q", sessionID, csrf.SessionKey(cookieToken))
		}
	})
}

func TestVerifyStepUpPasswordCountsFailuresAndNeverClearsThem(t *testing.T) {
	defaults := testutil.GetTestDefaults()
	hash, err := fndpw.Hash("operator-password")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	tests := []struct {
		name          string
		username      string
		password      string
		locked        bool
		verify        func(*auth.Manager, context.Context, string, string) error
		wantErr       bool
		wantFailures  int
		wantSuccesses int
	}{
		{
			"step-up right password leaves the count alone", "op", "operator-password", false,
			(*auth.Manager).VerifyStepUpPassword, false, 0, 0,
		},
		{
			"step-up wrong password counts toward the lock", "op", "wrong", false,
			(*auth.Manager).VerifyStepUpPassword, true, 1, 0,
		},
		{
			"step-up for a locked user is refused", "op", "operator-password", true,
			(*auth.Manager).VerifyStepUpPassword, true, 0, 0,
		},
		{
			"step-up for an unknown user counts like sign-in", "ghost", "operator-password", false,
			(*auth.Manager).VerifyStepUpPassword, true, 1, 0,
		},
		{
			"sign-in right password still clears the count", "op", "operator-password", false,
			(*auth.Manager).VerifyPasswordOnly, false, 0, 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := auth.NewManager(defaults.Auth.JWTSecret, defaults.Auth.Username, defaults.Auth.PasswordHash)
			defer m.Stop()
			store := newMockUserStore()
			store.passwords["op"] = hash
			store.locked["op"] = tt.locked
			m.SetUserStore(store)

			verifyErr := tt.verify(m, t.Context(), tt.username, tt.password)
			if (verifyErr != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", verifyErr, tt.wantErr)
			}
			if store.failures[tt.username] != tt.wantFailures || store.successes[tt.username] != tt.wantSuccesses {
				t.Errorf("failures %d successes %d, want %d and %d",
					store.failures[tt.username], store.successes[tt.username], tt.wantFailures, tt.wantSuccesses)
			}
		})
	}
}
