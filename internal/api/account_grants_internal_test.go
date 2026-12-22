// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/stepup"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/tokens"
)

const grantIssuer = "https://idp.example.test/"

// grantCase is one change to who can use Seed. The accounts u0 and u1 are
// viewers; path and body take the account's number, so a second attempt
// never fails for repeating the first.
type grantCase struct {
	name       string
	route      string // "METHOD pattern", as the registry declares it
	path       func(n string) string
	body       func(n string) string
	prepare    func(t *testing.T, s *Server, db *database.DB, n string)
	wantStatus int
	// lowRole is a user whose role does not reach the change; oper when empty.
	lowRole string
}

func userTarget(n string) string         { return "/api/v1/users/u" + n }
func fixed(v string) func(string) string { return func(string) string { return v } }

func patchUserCase(t *testing.T, name string, req UpdateUserRequest) grantCase {
	t.Helper()
	return grantCase{
		name: name, route: "PATCH /api/v1/users/{username}",
		path: userTarget, body: fixed(jsonBody(t, req)), wantStatus: http.StatusOK,
	}
}

func jsonBody(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(b)
}

// grantCases is every change to who can use Seed (D-SEED-167). A route in it
// needs a step-up; TestEveryIdentityWriteIsClassified ties it to the registry.
func grantCases(t *testing.T) []grantCase {
	t.Helper()
	yes, no := true, false
	deactivated := patchUserCase(t, "reactivate a user", UpdateUserRequest{IsActive: &yes})
	deactivated.prepare = func(t *testing.T, _ *Server, db *database.DB, n string) {
		t.Helper()
		if err := db.DeactivateUser(t.Context(), "u"+n); err != nil {
			t.Fatalf("deactivate u%s: %v", n, err)
		}
	}
	return []grantCase{
		{
			name: "create a user", route: "POST /api/v1/users", path: fixed("/api/v1/users"),
			body: func(n string) string {
				return jsonBody(t, CreateUserRequest{Username: "new" + n, Password: newPassphrase, Role: roles.Viewer})
			},
			wantStatus: http.StatusCreated,
		},
		patchUserCase(t, "raise a role", UpdateUserRequest{Role: roles.Admin}),
		patchUserCase(t, "set a role that is no higher", UpdateUserRequest{Role: roles.Viewer}),
		patchUserCase(t, "reset another user's password", UpdateUserRequest{Password: newPassphrase}),
		patchUserCase(t, "deactivate a user", UpdateUserRequest{IsActive: &no}),
		deactivated,
		{
			name: "delete a user", route: "DELETE /api/v1/users/{username}",
			path: userTarget, body: fixed(""), wantStatus: http.StatusNoContent,
		},
		{
			name: "link a single sign-on identity", route: "PUT /api/v1/users/{username}/sso-identity",
			path: func(n string) string { return userTarget(n) + "/sso-identity" },
			body: func(n string) string {
				return jsonBody(t, SSOIdentityLinkRequest{Issuer: grantIssuer, Subject: "subject-" + n})
			},
			wantStatus: http.StatusOK,
		},
		{
			name: "unlink a single sign-on identity", route: "DELETE /api/v1/users/{username}/sso-identity",
			path: func(n string) string { return userTarget(n) + "/sso-identity" }, body: fixed(""),
			prepare: func(t *testing.T, s *Server, _ *database.DB, n string) {
				t.Helper()
				if err := s.identitySSO.Link(t.Context(), "u"+n, grantIssuer, "subject-"+n); err != nil {
					t.Fatalf("link u%s: %v", n, err)
				}
			},
			wantStatus: http.StatusOK,
		},
		{
			name: "map a sign-on group to a role", route: "PUT /api/v1/sso/settings",
			path: fixed("/api/v1/sso/settings"),
			body: fixed(`{"providers":[{"enabled":true,"id":"corp","issuer":"` + grantIssuer + `","clientId":"seed",` +
				`"redirectUrl":"https://seed.example.test/api/v1/sso/callback",` +
				`"roleMap":[{"group":"everyone","role":"admin"}]}]}`),
			wantStatus: http.StatusOK,
		},
		{
			name: "mint an API token", route: "POST /api/v1/tokens", path: fixed("/api/v1/tokens"),
			body: func(n string) string {
				return jsonBody(t, MintTokenRequest{Name: "ci" + n, Scope: roles.Viewer})
			},
			wantStatus: http.StatusCreated, lowRole: "u0",
		},
		{
			name: "revoke an API token", route: "DELETE /api/v1/tokens/{tokenId}",
			path: func(n string) string { return "/api/v1/tokens/tok" + n }, body: fixed(""),
			prepare: func(t *testing.T, s *Server, _ *database.DB, n string) {
				t.Helper()
				mintFor(t, s, "tok"+n, "admin")
			},
			wantStatus: http.StatusNoContent, lowRole: "u0",
		},
	}
}

// mintFor stores an admin-scope API token and returns its plaintext.
func mintFor(t *testing.T, s *Server, id, owner string) string {
	t.Helper()
	plaintext := APITokenPrefix + strings.Repeat("0", 32) + id
	if err := s.identityTokens.Mint(t.Context(), tokens.Record{
		ID: id, OwnerUsername: owner, Name: id, TokenHash: hashAPIToken(plaintext),
		Prefix: plaintext[:apiTokenDisplayPrefix], CreatedAt: time.Now().UTC(), Scope: roles.Admin,
	}); err != nil {
		t.Fatalf("mint %s: %v", id, err)
	}
	return plaintext
}

// TestAccountGrantsNeedAFreshStepUp: each change to who can use Seed is
// refused with the step-up prompt when the token is missing, made up, expired
// or spent, and goes through once with a fresh one. The step-up adds to the
// role gate and never stands in for it, and an API token cannot make the
// change at all.
func TestAccountGrantsNeedAFreshStepUp(t *testing.T) {
	for _, tc := range grantCases(t) {
		t.Run(tc.name, func(t *testing.T) { runGrantCase(t, tc) })
	}
}

func runGrantCase(t *testing.T, tc grantCase) {
	t.Helper()
	s, db := stepUpServer(t)
	now := time.Now()
	s.stepUps = stepup.New(nil, func() time.Time { return now })
	s.setupRoutes() // the route-level guards hold the store they were built with
	// Several users, API tokens and single sign-on are Pro features.
	if res := s.licenseManager().StartTrial(); !res.Success {
		t.Fatalf("StartTrial: %s", res.Message)
	}
	for _, n := range []string{"0", "1"} {
		if _, err := db.CreateUser(t.Context(), "u"+n, "$2a$10$x", roles.Viewer); err != nil {
			t.Fatalf("create u%s: %v", n, err)
		}
		if tc.prepare != nil {
			tc.prepare(t, s, db, n)
		}
	}
	ss := newBrowsers(s)
	method, _, _ := strings.Cut(tc.route, " ")
	request := func(user, n string) *http.Request {
		return ss.request(t, method, tc.path(n), user, tc.body(n))
	}
	wantPrompt := func(name string, w *httptest.ResponseRecorder) {
		t.Helper()
		if !isStepUpRefusal(t, w) {
			t.Fatalf("%s: %d %s, want the step-up refusal", name, w.Code, w.Body)
		}
	}
	wantForbidden := func(name string, w *httptest.ResponseRecorder) {
		t.Helper()
		if w.Code != http.StatusForbidden || decodeErr(t, w).Field == stepUpHeader {
			t.Fatalf("%s: %d %s, want a 403 that does not ask for a step-up", name, w.Code, w.Body)
		}
	}

	wantPrompt("no step-up", serveRouted(s, request("admin", "0")))
	madeUp := request("admin", "0")
	madeUp.Header.Set(stepUpHeader, "made-up")
	wantPrompt("made-up step-up", serveRouted(s, madeUp))
	expired := withStepUp(t, s, request("admin", "0"))
	now = now.Add(stepup.Lifetime)
	wantPrompt("expired step-up", serveRouted(s, expired))

	low := tc.lowRole
	if low == "" {
		low = "oper"
	}
	wantForbidden("role too low", serveRouted(s, withStepUp(t, s, request(low, "0"))))
	pat := httptest.NewRequest(method, tc.path("0"), strings.NewReader(tc.body("0")))
	pat.Header.Set("Content-Type", "application/json")
	pat.Header.Set("Authorization", "Bearer "+mintFor(t, s, "caller", "admin"))
	wantForbidden("API token", serveRouted(s, pat))

	// The same change to the same target: had a refusal let it through, a
	// create would now conflict and a delete or revoke find nothing.
	fresh := withStepUp(t, s, request("admin", "0"))
	if w := serveRouted(s, fresh); w.Code != tc.wantStatus {
		t.Fatalf("fresh step-up: %d %s, want %d", w.Code, w.Body, tc.wantStatus)
	}
	spent := request("admin", "1")
	spent.Header.Set(stepUpHeader, fresh.Header.Get(stepUpHeader))
	wantPrompt("spent step-up", serveRouted(s, spent))
}

// TestOwnPasswordAndRoleNeedBothProofs: a step-up for the role does not stand
// in for the current password, and the current password does not stand in for
// the step-up.
func TestOwnPasswordAndRoleNeedBothProofs(t *testing.T) {
	s, db := stepUpServer(t)
	ss := newBrowsers(s)
	before := passwordHash(t, db, "admin")
	body := func(current string) string {
		return jsonBody(t, UpdateUserRequest{Password: newPassphrase, CurrentPassword: current, Role: roles.Admin})
	}

	if w := changePassword(t, ss, "admin", "admin", body(stepUpPassword), ""); !isStepUpRefusal(t, w) {
		t.Errorf("current password only: %d %s, want the step-up refusal", w.Code, w.Body)
	}
	w := changePassword(t, ss, "admin", "admin", body(""), adminStepUp(t, ss))
	if b := decodeErr(t, w); w.Code != http.StatusBadRequest || b.Field != "currentPassword" {
		t.Errorf("step-up only: %d %s, want 400 on currentPassword", w.Code, w.Body)
	}
	if passwordHash(t, db, "admin") != before {
		t.Error("a refused change set the password")
	}
}

// isIdentityPath reports whether a route is about who can use Seed, by the
// words in its path.
func isIdentityPath(path string) bool {
	words := []string{
		"account", "accounts", "auth", "invite", "invites", "recovery", "role", "roles",
		"setup", "sso", "token", "tokens", "user", "users",
	}
	return slices.ContainsFunc(strings.Split(path, "/"), func(segment string) bool {
		return slices.Contains(words, segment)
	})
}

// identityWritesWithoutStepUp returns the identity routes that change something
// but do not take a step-up, each with why.
func identityWritesWithoutStepUp() map[string]string {
	return map[string]string{
		"POST /api/v1/auth/login":                    "is the sign-in",
		"POST /api/v1/auth/login/totp":               "is the sign-in's second factor",
		"POST /api/v1/auth/webauthn/login/begin":     "is the sign-in",
		"POST /api/v1/auth/webauthn/login/finish":    "is the sign-in",
		"POST /api/v1/auth/logout":                   "ends the caller's own session",
		"POST /api/v1/auth/refresh":                  "extends the caller's own session",
		"POST /api/v1/auth/step-up":                  "is the step-up",
		"POST /api/v1/auth/step-up/sso":              "is the step-up",
		"POST /api/v1/auth/step-up/sso/claim":        "is the step-up",
		"POST /api/v1/auth/totp/setup":               "changes the caller's own second factor",
		"POST /api/v1/auth/totp/verify":              "changes the caller's own second factor",
		"POST /api/v1/auth/totp/disable":             "changes the caller's own second factor",
		"POST /api/v1/auth/webauthn/register/begin":  "changes the caller's own second factor",
		"POST /api/v1/auth/webauthn/register/finish": "changes the caller's own second factor",
		"POST /api/v1/setup/complete":                "runs before any account exists, on the setup code",
		"POST /api/v1/recovery/complete":             "runs signed out, on the recovery code",
		"POST /api/v1/recovery/passkey/begin":        "runs signed out, on the passkey",
		"POST /api/v1/recovery/passkey/finish":       "runs signed out, on the passkey",
		"POST /api/v1/recovery/passkey/complete":     "runs signed out, on the passkey",
		"PUT /api/v1/users/me/dashboard":             "saves the caller's own page layout",
	}
}

// TestEveryIdentityWriteIsClassified holds every state-changing identity
// route in the registry to one of two lists: the changes above, which are
// driven through the server without a step-up and must be refused, or the
// exemptions. A new route in neither fails here, so it cannot ship without
// the question being answered.
func TestEveryIdentityWriteIsClassified(t *testing.T) {
	gated := map[string]bool{}
	for _, tc := range grantCases(t) {
		gated[tc.route] = true
	}
	exempt := identityWritesWithoutStepUp()
	registered := map[string]bool{}
	for _, p := range RouteManifest() {
		if !isIdentityPath(p.Path) {
			continue
		}
		for _, method := range p.Methods {
			if method == http.MethodGet || method == http.MethodHead {
				continue
			}
			key := method + " " + p.Path
			registered[key] = true
			_, isExempt := exempt[key]
			if gated[key] == isExempt {
				t.Errorf("%s: gated = %v, exempt = %v; list it in grantCases or, with a reason, in "+
					"identityWritesWithoutStepUp", key, gated[key], isExempt)
			}
		}
	}
	for key := range gated {
		if !registered[key] {
			t.Errorf("grantCases names %s, which is not registered", key)
		}
	}
	for key := range exempt {
		if !registered[key] {
			t.Errorf("identityWritesWithoutStepUp names %s, which is not registered", key)
		}
	}
}
