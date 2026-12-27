// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/session"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/tokens"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/license"
)

// apiTokenTestSetup wires up the minimum surface needed by the
// token handlers: a temp SQLite DB + license manager rooted at a
// tmpdir so test runs don't touch the developer's real license.
func apiTokenTestSetup(t *testing.T) (*Server, *license.Manager, *database.DB) {
	t.Helper()
	db, openErr := database.Open(dbtest.Path(t))
	if openErr != nil {
		t.Fatalf("open db: %v", openErr)
	}
	t.Cleanup(func() { _ = db.Close() })

	// Seed the usernames these tests mint tokens for. The hardening
	// migration added FOREIGN KEY (owner_username) REFERENCES users
	// ON DELETE CASCADE on api_tokens, so any owner referenced by an
	// inserted token must exist as a users row first.
	for _, name := range []string{"alice", "bob", "carol"} {
		_, createErr := db.CreateUser(t.Context(), name, "$2a$10$x", roles.Admin)
		if createErr != nil {
			t.Fatalf("seed user %q: %v", name, createErr)
		}
	}

	licenseDir := t.TempDir()
	mgr, mgrErr := license.NewManagerWithDir(licenseDir)
	if mgrErr != nil {
		t.Fatalf("license manager: %v", mgrErr)
	}

	s := &Server{}
	s.withRouteDeps(t)
	s.persist = app.NewPersistence(db)
	s.licenseMgr = mgr
	// Wire the discovery use-cases so routed handlers (e.g. the
	// /discovery/engine/events SSE policy test) have a non-nil use-case; the
	// engine stays nil here, so they degrade to the unavailable (503) path.
	s.initDiscoveryUseCases()
	// Wire the identity use-cases (ADR-0024) so the token handlers and
	// callerRole resolve through the repository ports against the seeded store.
	s.initIdentityUseCases()
	return s, mgr, db
}

func newAuthedRequest(method, path string, body []byte, username string) *http.Request {
	var bodyReader *bytes.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}
	var req *http.Request
	if bodyReader != nil {
		req = httptest.NewRequest(method, path, bodyReader)
	} else {
		req = httptest.NewRequest(method, path, http.NoBody)
	}
	// The authenticated identity on the request context is the contract
	// between the JWT/token middleware and downstream handlers (#2632, where
	// it was a spoofable header); stamping it directly stands in for the
	// middleware in a unit test, which is what we want here.
	return req.WithContext(auth.WithUsername(req.Context(), username))
}

// newSteppedUpRequest is newAuthedRequest from a browser session that has
// just confirmed a step-up, as an account grant needs (D-SEED-167).
func newSteppedUpRequest(t *testing.T, s *Server, method, path string, body []byte, username string) *http.Request {
	t.Helper()
	req := newAuthedRequest(method, path, body, username)
	claims := session.Claims{
		Username: username, SessionID: "test-session-" + username, Kind: session.KindBrowser, Epoch: 1,
	}
	token, _, err := s.stepUps.GrantVerified(req.Context(), claims, func(context.Context) error { return nil })
	if err != nil {
		t.Fatalf("grant a step-up: %v", err)
	}
	req.Header.Set(stepUpHeader, token)
	req = req.WithContext(auth.WithSession(req.Context(), claims))
	role, _ := s.callerRole(req)
	return req.WithContext(users.WithCaller(req.Context(),
		users.Caller{Username: username, Epoch: claims.Epoch, Role: role}))
}

func TestMintRequiresPro_NoLicense(t *testing.T) {
	t.Parallel()
	s, _, _ := apiTokenTestSetup(t)
	// No StartTrial → license state is nil → the tokens use-case LicenseGate
	// (HasFeature "rest_api") returns false → mint is rejected with 422.

	body, _ := json.Marshal(MintTokenRequest{Name: "ci"})
	req := newSteppedUpRequest(t, s, http.MethodPost, APIVersionPrefix+"/tokens", body, "alice")
	w := httptest.NewRecorder()
	s.handleAPITokens(w, req)

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422; body=%s", w.Code, w.Body.String())
	}
	var got apierr.Body
	if err := json.NewDecoder(w.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Code != apierr.Precondition || got.Message == "" || !strings.Contains(got.Hint, "14-day Pro trial") {
		t.Errorf("body = %+v, want precondition naming the Pro tier offering the trial", got)
	}
	// The licence refusal comes before step-up, so the step-up token is
	// still unspent for a retry once the tier allows minting.
	claims, err := stepUpClaims(req)
	if err != nil {
		t.Fatalf("step-up claims: %v", err)
	}
	if redeemErr := s.stepUps.Redeem(claims, req.Header.Get(stepUpHeader)); redeemErr != nil {
		t.Errorf("step-up token was spent on a refused mint: %v", redeemErr)
	}
}

func TestMintRequiresPro_TrialAllowed(t *testing.T) {
	t.Parallel()
	s, mgr, _ := apiTokenTestSetup(t)
	if res := mgr.StartTrial(); !res.Success {
		t.Fatalf("StartTrial: %s", res.Message)
	}

	body, _ := json.Marshal(MintTokenRequest{Name: "ci-bot"})
	req := newSteppedUpRequest(t, s, http.MethodPost, APIVersionPrefix+"/tokens", body, "alice")
	w := httptest.NewRecorder()
	s.handleAPITokens(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", w.Code, w.Body.String())
	}
	var out MintTokenResponse
	if err := json.NewDecoder(w.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !strings.HasPrefix(out.Token, tokens.Prefix) {
		t.Errorf("token missing prefix: %q", out.Token)
	}
	if out.Prefix == "" || !strings.HasPrefix(out.Token, out.Prefix) {
		t.Errorf("prefix mismatch: token=%q prefix=%q", out.Token, out.Prefix)
	}
	if out.Scope != roles.Viewer {
		t.Errorf("a token minted without a scope has scope %q, want viewer", out.Scope)
	}
}

func TestMintRejectsEmptyName(t *testing.T) {
	t.Parallel()
	s, mgr, _ := apiTokenTestSetup(t)
	mgr.StartTrial()

	body, _ := json.Marshal(MintTokenRequest{Name: "   "})
	req := newSteppedUpRequest(t, s, http.MethodPost, APIVersionPrefix+"/tokens", body, "alice")
	w := httptest.NewRecorder()
	s.handleAPITokens(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400; body=%s", w.Code, w.Body.String())
	}
}

func TestMintRequiresAuthentication(t *testing.T) {
	t.Parallel()
	s, mgr, _ := apiTokenTestSetup(t)
	mgr.StartTrial()

	body, _ := json.Marshal(MintTokenRequest{Name: "no-user"})
	req := newAuthedRequest(http.MethodPost, APIVersionPrefix+"/tokens", body, "")
	w := httptest.NewRecorder()
	s.handleAPITokens(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401; body=%s", w.Code, w.Body.String())
	}
}

// TestMintNeedsTheCurrentSession: a session older than the account's current
// credentials cannot mint a token.
func TestMintNeedsTheCurrentSession(t *testing.T) {
	t.Parallel()
	s, mgr, db := apiTokenTestSetup(t)
	mgr.StartTrial()
	body, _ := json.Marshal(MintTokenRequest{Name: "ci"})
	req := newSteppedUpRequest(t, s, http.MethodPost, APIVersionPrefix+"/tokens", body, "alice")
	if err := db.IncrementTokenVersion(t.Context(), "alice"); err != nil {
		t.Fatalf("move the epoch: %v", err)
	}

	w := httptest.NewRecorder()
	s.handleAPITokens(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", w.Code)
	}
	if hasToken(t, db, "alice") {
		t.Error("a token was stored")
	}
}

func TestListAndRevokeRoundTrip(t *testing.T) {
	t.Parallel()
	s, mgr, _ := apiTokenTestSetup(t)
	mgr.StartTrial()

	// Mint.
	body, _ := json.Marshal(MintTokenRequest{Name: "tok1"})
	w := httptest.NewRecorder()
	s.handleAPITokens(w, newSteppedUpRequest(t, s, http.MethodPost, APIVersionPrefix+"/tokens", body, "alice"))
	if w.Code != http.StatusCreated {
		t.Fatalf("mint failed: %d %s", w.Code, w.Body.String())
	}
	var minted MintTokenResponse
	_ = json.NewDecoder(w.Body).Decode(&minted)

	// List shows it.
	w = httptest.NewRecorder()
	s.handleAPITokens(w, newAuthedRequest(http.MethodGet, APIVersionPrefix+"/tokens", nil, "alice"))
	if w.Code != http.StatusOK {
		t.Fatalf("list failed: %d", w.Code)
	}
	var list []TokenListItem
	if err := json.NewDecoder(w.Body).Decode(&list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list) != 1 || list[0].ID != minted.ID {
		t.Errorf("list mismatch: %+v", list)
	}

	// Revoke.
	w = httptest.NewRecorder()
	routed(tokenPath, s.handleAPITokenRevoke)(w,
		newAuthedRequest(http.MethodDelete, APIVersionPrefix+"/tokens/"+minted.ID, nil, "alice"))
	if w.Code != http.StatusNoContent {
		t.Errorf("revoke status = %d, want 204; body=%s", w.Code, w.Body.String())
	}

	// Revoke again is 404.
	w = httptest.NewRecorder()
	routed(tokenPath, s.handleAPITokenRevoke)(w,
		newAuthedRequest(http.MethodDelete, APIVersionPrefix+"/tokens/"+minted.ID, nil, "alice"))
	if w.Code != http.StatusNotFound {
		t.Errorf("second revoke status = %d, want 404", w.Code)
	}
}

func TestRevokeForeignTokenFails(t *testing.T) {
	t.Parallel()
	s, mgr, _ := apiTokenTestSetup(t)
	mgr.StartTrial()

	// Alice mints.
	body, _ := json.Marshal(MintTokenRequest{Name: "alice-tok"})
	w := httptest.NewRecorder()
	s.handleAPITokens(w, newSteppedUpRequest(t, s, http.MethodPost, APIVersionPrefix+"/tokens", body, "alice"))
	var minted MintTokenResponse
	_ = json.NewDecoder(w.Body).Decode(&minted)

	// Bob tries to revoke Alice's token.
	w = httptest.NewRecorder()
	routed(tokenPath, s.handleAPITokenRevoke)(w,
		newAuthedRequest(http.MethodDelete, APIVersionPrefix+"/tokens/"+minted.ID, nil, "bob"))
	if w.Code != http.StatusNotFound {
		t.Errorf("bob revoking alice's token: status = %d, want 404 (silent reject)", w.Code)
	}
}

func TestAPITokenMiddlewareResolvesValidToken(t *testing.T) {
	t.Parallel()
	s, mgr, db := apiTokenTestSetup(t)
	mgr.StartTrial()

	// Mint a token directly via the repo so we have the plaintext.
	rec, plaintext, err := tokens.New("carol", "ci", roles.Admin)
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}
	if insErr := database.NewAPITokenRepository(db).Insert(context.Background(), rec); insErr != nil {
		t.Fatalf("insert: %v", insErr)
	}

	var capturedUser string
	next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		capturedUser = auth.UsernameFromContext(r.Context())
	})
	mw := apiTokenMiddleware(s.identityTokens.Resolve, s.resolveClientID, s.proxies, next)

	req := httptest.NewRequest(http.MethodGet, APIVersionPrefix+"/anything", http.NoBody)
	req.Header.Set("Authorization", "Bearer "+plaintext)
	w := httptest.NewRecorder()
	mw.ServeHTTP(w, req)

	if capturedUser != "carol" {
		t.Errorf("captured user = %q, want %q (status=%d)", capturedUser, "carol", w.Code)
	}
}

func TestAPITokenMiddlewareRejectsBadToken(t *testing.T) {
	t.Parallel()
	s, _, _ := apiTokenTestSetup(t)

	called := false
	next := http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) { called = true })
	mw := apiTokenMiddleware(s.identityTokens.Resolve, s.resolveClientID, s.proxies, next)

	req := httptest.NewRequest(http.MethodGet, APIVersionPrefix+"/anything", http.NoBody)
	req.Header.Set("Authorization", "Bearer "+tokens.Prefix+"deadbeef")
	w := httptest.NewRecorder()
	mw.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", w.Code)
	}
	if called {
		t.Error("next handler should not run when token is invalid")
	}
}

func TestAPITokenMiddlewareFallsThroughForJWT(t *testing.T) {
	t.Parallel()
	s, _, _ := apiTokenTestSetup(t)

	called := false
	next := http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) { called = true })
	mw := apiTokenMiddleware(s.identityTokens.Resolve, s.resolveClientID, s.proxies, next)

	req := httptest.NewRequest(http.MethodGet, APIVersionPrefix+"/anything", http.NoBody)
	req.Header.Set("Authorization", "Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.fake.fake")
	w := httptest.NewRecorder()
	mw.ServeHTTP(w, req)

	if !called {
		t.Error("non-PAT bearer should fall through to next middleware")
	}
}

func TestAPITokenMiddlewareSkipsNonAPI(t *testing.T) {
	t.Parallel()
	s, _, _ := apiTokenTestSetup(t)

	called := false
	next := http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) { called = true })
	mw := apiTokenMiddleware(s.identityTokens.Resolve, s.resolveClientID, s.proxies, next)

	req := httptest.NewRequest(http.MethodGet, "/static/app.js", http.NoBody)
	req.Header.Set("Authorization", "Bearer "+tokens.Prefix+"anything")
	w := httptest.NewRecorder()
	mw.ServeHTTP(w, req)

	if !called {
		t.Error("non-API path should bypass token middleware")
	}
}
