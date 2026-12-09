package auth_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/testutil"
)

// TestMiddlewareTrustsOnlyTheResolvedPATMarker pins the shape of the #2450 fix
// at the JWT middleware: a request skips JWT validation only when the PAT
// middleware resolved its token and marked the context. A bearer that merely
// looks like a PAT is not enough — the prefix is caller-controlled.
func TestMiddlewareTrustsOnlyTheResolvedPATMarker(t *testing.T) {
	t.Parallel()
	m := auth.NewManager("", "", "")
	t.Cleanup(m.Stop)

	reached := false
	handler := m.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	request := func(marked bool) *http.Request {
		r := httptest.NewRequest(http.MethodPut, "/api/v1/settings", http.NoBody)
		r.Header.Set("Authorization", "Bearer sd_pat_deadbeef")
		if marked {
			r = r.WithContext(auth.WithAPITokenAuth(r.Context()))
		}
		return r
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, request(false))
	if reached || rec.Code != http.StatusUnauthorized {
		t.Errorf("unmarked PAT-shaped bearer: reached=%t status=%d, want refused with 401", reached, rec.Code)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, request(true))
	if !reached {
		t.Errorf("a PAT-authenticated request was refused: %d %s", rec.Code, rec.Body.String())
	}
}

// TestMFAPendingTokenIsSinglePurpose: the pending token names its user, and an
// access token is not accepted in its place.
func TestMFAPendingTokenIsSinglePurpose(t *testing.T) {
	t.Parallel()
	m := auth.NewManager("", "", "")
	t.Cleanup(m.Stop)

	pending, err := m.GenerateMFAPendingToken(t.Context(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	if user, validateErr := m.ValidateMFAPendingToken(pending); validateErr != nil || user != "alice" {
		t.Errorf("ValidateMFAPendingToken(pending) = %q, %v; want alice", user, validateErr)
	}

	access, err := m.GenerateToken(t.Context(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	for name, token := range map[string]string{"access token": access, "empty": "", "garbage": "a.b.c"} {
		if _, validateErr := m.ValidateMFAPendingToken(token); !errors.Is(validateErr, auth.ErrInvalidMFAToken) {
			t.Errorf("ValidateMFAPendingToken(%s) error = %v, want ErrInvalidMFAToken", name, validateErr)
		}
	}
	if _, emptyErr := m.GenerateMFAPendingToken(t.Context(), ""); !errors.Is(emptyErr, auth.ErrInvalidMFAToken) {
		t.Errorf("GenerateMFAPendingToken(\"\") error = %v, want ErrInvalidMFAToken", emptyErr)
	}
}

// Only an access token authenticates a request. A refresh token lives a week
// and an MFA-pending token proves only the password step, so neither may
// stand in for one, from the session cookie or as a bearer.
func TestMiddlewareAcceptsOnlyAnAccessToken(t *testing.T) {
	t.Parallel()
	defaults := testutil.GetTestDefaults()
	m := auth.NewManager(defaults.Auth.JWTSecret, defaults.Auth.Username, defaults.Auth.PasswordHash)
	ctx := context.Background()

	access, err := m.GenerateAccessToken(ctx, defaults.Auth.Username)
	if err != nil {
		t.Fatal(err)
	}
	refresh, err := m.GenerateRefreshToken(ctx, defaults.Auth.Username)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := m.GenerateMFAPendingToken(ctx, defaults.Auth.Username)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name   string
		token  string
		cookie bool
		want   int
	}{
		{"access cookie", access, true, http.StatusOK},
		{"access bearer", access, false, http.StatusOK},
		{"refresh token in the access cookie", refresh, true, http.StatusUnauthorized},
		{"refresh token as a bearer", refresh, false, http.StatusUnauthorized},
		{"mfa-pending token in the access cookie", pending, true, http.StatusUnauthorized},
		{"mfa-pending token as a bearer", pending, false, http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := m.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
			}))
			req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/status", nil)
			if tt.cookie {
				req.AddCookie(&http.Cookie{Name: auth.CookieNameAccess, Value: tt.token})
			} else {
				req.Header.Set("Authorization", "Bearer "+tt.token)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}
