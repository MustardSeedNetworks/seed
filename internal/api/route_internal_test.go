package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/csrf"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver/route"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
)

// TestCSRFExemptionsArePinned names every authenticated route that takes a
// state-changing method without CSRF (#1223). A new exemption must be added
// here deliberately: it is a pre-session or non-state-changing endpoint, never
// a data-mutating route. Unauthenticated routes are the pre-session steps,
// which cannot carry a token (#2391).
func TestCSRFExemptionsArePinned(t *testing.T) {
	t.Parallel()
	s := newRoutePolicyServer(t)
	want := []string{
		APIVersionPrefix + "/reporting/logs/client", // the logger runs before a token exists
	}
	var got []string
	for _, p := range s.routes.Policies() {
		if p.Auth && !p.CSRF && takesStateChangingMethod(p) {
			got = append(got, p.Path)
		}
		if !p.Auth && p.CSRF {
			t.Errorf("%s declares CSRF without Auth; a pre-session route cannot carry a token", p.Path)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("authenticated state-changing routes without CSRF = %v, want %v", got, want)
	}
}

func takesStateChangingMethod(p route.Policy) bool {
	if len(p.Methods) == 0 {
		return true
	}
	return slices.ContainsFunc(p.Methods, func(m string) bool {
		return m != http.MethodGet && m != http.MethodHead && m != http.MethodOptions
	})
}

// TestRegistrarRefusalsUseSeedEnvelope pins the Registrar's own refusals to
// the codes and messages seed answered before it adopted the shared registrar.
func TestRegistrarRefusalsUseSeedEnvelope(t *testing.T) {
	t.Parallel()
	s := &Server{}
	s.withRouteDeps(t)
	reg := s.newRegistrar()
	reg.RegisterAll([]route.Route{
		{Path: "/panic", Handler: func(http.ResponseWriter, *http.Request) { panic("boom") }},
		{Path: "/get-only", Handler: func(http.ResponseWriter, *http.Request) {}, Methods: []string{http.MethodGet}},
		{Path: "/csrf", Handler: func(http.ResponseWriter, *http.Request) {}, CSRF: true},
	})
	handler := i18n.Middleware()(reg.Handler())

	access := s.TestAccessToken(t, "admin")
	tests := []struct {
		name, method, path string
		session            bool
		wantStatus         int
		wantCode, wantMsg  string
	}{
		{
			"recovered panic", http.MethodGet, "/panic", false, http.StatusInternalServerError,
			string(apierr.Internal), "An internal error occurred",
		},
		{
			"undeclared method", http.MethodPost, "/get-only", false, http.StatusMethodNotAllowed,
			string(apierr.InvalidInput), "Method not allowed",
		},
		{
			"missing CSRF token", http.MethodPost, "/csrf", true, http.StatusForbidden,
			string(apierr.PermissionDenied), "CSRF token",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequest(tc.method, tc.path, http.NoBody)
			if tc.session {
				req.Header.Set("Authorization", "Bearer "+access)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			var body apierr.Body
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode %q: %v", rec.Body.String(), err)
			}
			if rec.Code != tc.wantStatus || string(body.Code) != tc.wantCode ||
				!strings.HasPrefix(body.Message, tc.wantMsg) {
				t.Errorf("%s %s = %d %s %q, want %d %s %q…", tc.method, tc.path,
					rec.Code, body.Code, body.Message, tc.wantStatus, tc.wantCode, tc.wantMsg)
			}
			// The ID the operator quotes is the one the access log and the
			// cause's log line carry.
			if body.RequestID == "" || body.RequestID != rec.Header().Get("X-Request-ID") {
				t.Errorf("requestId = %q, header = %q; want the same non-empty ID",
					body.RequestID, rec.Header().Get("X-Request-ID"))
			}
		})
	}
}

// TestPreSessionRoutesAreUnauthenticated pins the /api routes that run before
// the caller holds a session — sign-in and its second factor, refresh,
// first-run setup, recovery, the OAuth handshake (#478, #2391) and the
// certificate download (D-SEED-125). Every other
// /api route declares Auth.
func TestPreSessionRoutesAreUnauthenticated(t *testing.T) {
	t.Parallel()
	s := newRoutePolicyServer(t)

	want := []string{
		APIVersionPrefix + "/auth/login",
		APIVersionPrefix + "/auth/refresh",
		// Logout revokes whichever cookie it is sent, so an expired access
		// cookie cannot leave the refresh token live.
		APIVersionPrefix + "/auth/logout",
		APIVersionPrefix + "/auth/login/totp",
		APIVersionPrefix + "/auth/webauthn/login/begin",
		APIVersionPrefix + "/auth/webauthn/login/finish",
		APIVersionPrefix + "/setup/status",
		APIVersionPrefix + "/setup/complete",
		APIVersionPrefix + "/recovery/status",
		APIVersionPrefix + "/recovery/complete",
		// "Forgot password" with a passkey: no session exists yet.
		APIVersionPrefix + "/recovery/passkey/begin",
		APIVersionPrefix + "/recovery/passkey/finish",
		APIVersionPrefix + "/recovery/passkey/complete",
		APIVersionPrefix + "/sso/providers",
		APIVersionPrefix + "/sso/login",
		APIVersionPrefix + "/sso/callback",
		// The public certificate, offered on the sign-in page so a browser can
		// trust Seed before anyone signs in (D-SEED-125).
		APIVersionPrefix + "/certificate",
	}
	var got []string
	for _, p := range s.routes.Policies() {
		if p.Auth || !strings.HasPrefix(p.Path, "/api/") {
			continue
		}
		got = append(got, p.Path)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("unauthenticated /api routes = %v, want %v", got, want)
	}
}

// TestCSRFSessionKey: a resolved PAT and a request without a session pass
// CSRF (nothing ambient to forge); a session's access token is keyed by its
// hash.
func TestCSRFSessionKey(t *testing.T) {
	t.Parallel()
	s := &Server{}
	s.withRouteDeps(t)
	const bearer = "header.payload.signature"
	sessionReq := httptest.NewRequest(http.MethodPost, "/api/v1/x", http.NoBody)
	sessionReq.Header.Set("Authorization", "Bearer "+bearer)
	pat := httptest.NewRequest(http.MethodPost, "/api/v1/x", http.NoBody)
	pat.Header.Set("Authorization", "Bearer "+bearer)
	pat = pat.WithContext(auth.WithAPITokenAuth(pat.Context()))

	if key, ok := s.csrfSessionKey(sessionReq); !ok || key != csrf.SessionKey(bearer) {
		t.Errorf("session token: key=%q ok=%t, want sha256 of the token", key, ok)
	}
	cookieReq := httptest.NewRequest(http.MethodPost, "/api/v1/x", http.NoBody)
	cookieReq.AddCookie(&http.Cookie{Name: CookieAccess, Value: bearer})
	if key, ok := s.csrfSessionKey(cookieReq); !ok || key != csrf.SessionKey(bearer) {
		t.Errorf("session cookie: key=%q ok=%t, want sha256 of the token", key, ok)
	}
	if key, ok := s.csrfSessionKey(pat); ok || key != "" {
		t.Errorf("resolved PAT: key=%q ok=%t, want no session", key, ok)
	}
	if key, ok := s.csrfSessionKey(httptest.NewRequest(http.MethodPost, "/api/v1/x", http.NoBody)); ok || key != "" {
		t.Errorf("no credential: key=%q ok=%t, want no session", key, ok)
	}
}

// TestScopeGateRefusesAnUnknownScope: a route declaring a scope the registry
// cannot enforce stops the daemon at registration instead of serving
// unprotected.
func TestScopeGateRefusesAnUnknownScope(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Error("scopeGate(\"viewer\") did not panic")
		}
	}()
	(&Server{}).scopeGate("viewer")
}
