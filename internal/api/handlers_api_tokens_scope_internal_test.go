// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/tokens"
)

// TestCallerRole_ClampsOnTokenScope proves the #1255 auth-time clamp:
// a token scope below the owner's role caps the effective role; at or
// above the owner's role is a no-op (no escalation possible).
func TestCallerRole_ClampsOnTokenScope(t *testing.T) {
	t.Parallel()
	s, _, db := usersTestSetup(t) // seeds "admin"
	seedRoledUser(t, db, "operator1", roles.Operator)

	cases := []struct {
		owner     string
		scope     string
		wantRole  string
		wantOK    bool
		wantClamp bool
	}{
		// Admin owner gets clamped down by viewer-scoped token.
		{"admin", "viewer", roles.Viewer, true, true},
		{"admin", "operator", roles.Operator, true, true},
		// A session has no token, so no cap.
		{"admin", "", roles.Admin, true, false},
		// Scope at owner's level is a no-op.
		{"admin", "admin", roles.Admin, true, false},
		// Operator owner can be clamped down to viewer.
		{"operator1", "viewer", roles.Viewer, true, true},
		// Scope above owner's role can't escalate — owner's role wins.
		{"operator1", "admin", roles.Operator, true, false},
		// A scope that is not a role gives none.
		{"admin", "superuser", "", false, false},
	}
	for _, c := range cases {
		req := newAuthedRequest(http.MethodGet, APIVersionPrefix+"/x", nil, c.owner)
		if c.scope != "" {
			req = req.WithContext(auth.WithTokenScope(req.Context(), c.scope))
		}
		role, ok := s.callerRole(req)
		if ok != c.wantOK || role != c.wantRole {
			t.Errorf("callerRole(owner=%s,scope=%q) = (%q,%v), want (%q,%v)",
				c.owner, c.scope, role, ok, c.wantRole, c.wantOK)
		}
	}
}

// A scope that names no role gives none, with a user store or without.
func TestTokenScopeWithoutARoleGivesNoRights(t *testing.T) {
	t.Parallel()
	stored, _, _ := usersTestSetup(t)
	for name, s := range map[string]*Server{"user store": stored, "no user store": {}} {
		for scope, want := range map[string]string{"": "", "superuser": "", "Admin": "", roles.Viewer: roles.Viewer} {
			req := newAuthedRequest(http.MethodPost, APIVersionPrefix+"/x", nil, "admin")
			req = req.WithContext(auth.WithTokenScope(req.Context(), scope))
			if role, ok := s.callerRole(req); role != want || ok != (want != "") {
				t.Errorf("%s, scope %q: role %q, %v, want %q", name, scope, role, ok, want)
			}
			if s.callerIsAdmin(req) || s.callerEditsAlerting(req) {
				t.Errorf("%s, scope %q: counts as an administrator or operator", name, scope)
			}
			if s.requireRole(httptest.NewRecorder(), req, roles.Viewer) != (want != "") {
				t.Errorf("%s, scope %q: the write gate decides otherwise", name, scope)
			}
		}
	}
}

// Reads ask for no role, so the token itself is refused.
func TestTokenWithAnUnknownScopeIsRefused(t *testing.T) {
	t.Parallel()
	s, _, _ := usersTestSetup(t)
	for scope, admitted := range map[string]bool{"": false, "superuser": false, "Admin": false, roles.Viewer: true} {
		called := false
		resolve := func(context.Context, string) (tokens.Record, bool) {
			return tokens.Record{OwnerUsername: "admin", Scope: scope}, true
		}
		handler := apiTokenMiddleware(resolve, s.resolveClientID, s.proxies,
			http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
		req := httptest.NewRequest(http.MethodGet, APIVersionPrefix+"/devices", http.NoBody)
		req.Header.Set("Authorization", "Bearer "+tokens.Prefix+"x")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if called != admitted || !admitted && w.Code != http.StatusUnauthorized {
			t.Errorf("scope %q: admitted %v with %d, want %v", scope, called, w.Code, admitted)
		}
	}
}

// TestWriteGate_ViewerScopedAdminTokenBlocksWrites proves end-to-end
// that an admin-owned PAT with scope=viewer is rejected by the write
// gate the same way a real viewer would be — the central #1226 gate
// reads the clamped role from callerRole, no special case needed.
func TestWriteGate_ViewerScopedAdminTokenBlocksWrites(t *testing.T) {
	t.Parallel()
	s, _, _ := usersTestSetup(t)

	// As "admin", the write gate would let the request through.
	req := newAuthedRequest(http.MethodPost, APIVersionPrefix+"/probe", nil, "admin")
	w := httptest.NewRecorder()
	if !s.requireRole(w, req, roles.Operator) {
		t.Fatalf("admin without scope must clear gate, got %d", w.Code)
	}

	// Same admin caller, but the PAT clamped them to viewer.
	req = newAuthedRequest(http.MethodPost, APIVersionPrefix+"/probe", nil, "admin")
	req = req.WithContext(auth.WithTokenScope(req.Context(), roles.Viewer))
	w = httptest.NewRecorder()
	if s.requireRole(w, req, roles.Operator) {
		t.Errorf("admin-owned viewer-scoped token must be blocked by write gate, status=%d", w.Code)
	}
	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", w.Code)
	}
}

// TestAPITokenRepo_ScopeRoundtrips proves the schema + Insert/Find/List
// path persists and reads back the per-token scope.
func TestAPITokenRepo_ScopeRoundtrips(t *testing.T) {
	t.Parallel()
	_, _, db := usersTestSetup(t)
	repo := database.NewAPITokenRepository(db)

	// Seed two tokens for "admin": one viewer-scoped, one from before scopes.
	rec1 := tokens.Record{
		ID: "t1", OwnerUsername: "admin", Name: "ci-readonly",
		TokenHash: "hash1", Prefix: "sd_pat_abcde", Scope: roles.Viewer,
	}
	rec2 := tokens.Record{
		ID: "t2", OwnerUsername: "admin", Name: "all-access",
		TokenHash: "hash2", Prefix: "sd_pat_fghij", Scope: roles.Admin,
	}
	if err := repo.Insert(t.Context(), rec1); err != nil {
		t.Fatalf("insert t1: %v", err)
	}
	if err := repo.Insert(t.Context(), rec2); err != nil {
		t.Fatalf("insert t2: %v", err)
	}

	got1, err := repo.FindActiveByHash(t.Context(), "hash1")
	if err != nil {
		t.Fatalf("find t1: %v", err)
	}
	if got1.Scope != roles.Viewer {
		t.Errorf("scope round-trip: got %q, want %q", got1.Scope, roles.Viewer)
	}

	// The list keeps the one without a scope, so that it can be revoked.
	if _, err = db.Exec(t.Context(), `UPDATE api_tokens SET scope = NULL WHERE id = 't2'`); err != nil {
		t.Fatal(err)
	}
	list, err := repo.ListByOwner(t.Context(), "admin")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	scopes := map[string]string{}
	for _, r := range list {
		scopes[r.ID] = r.Scope
	}
	if scopes["t1"] != roles.Viewer || scopes["t2"] != "" {
		t.Errorf("list scopes: got %v, want t1=viewer t2=''", scopes)
	}
}

// TestMintAPIToken_RejectsScopeAboveOwner proves the mint handler
// refuses to issue a token with a scope higher than the minter's role
// — that would be a one-line escalation if accepted.
func TestMintAPIToken_RejectsScopeAboveOwner(t *testing.T) {
	t.Parallel()
	s, mgr, db := usersTestSetup(t)
	if r := mgr.StartTrial(); !r.Success { // mint requires Pro
		t.Fatalf("StartTrial: %s", r.Message)
	}
	seedRoledUser(t, db, "operator1", roles.Operator)
	// Operator tries to mint an admin-scoped token.
	req := newAuthedRequest(http.MethodPost, APIVersionPrefix+"/tokens",
		[]byte(`{"name":"escalate","scope":"admin"}`), "operator1")
	w := httptest.NewRecorder()
	s.handleAPITokens(w, req)
	if w.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403; body=%s", w.Code, w.Body.String())
	}
}

// TestMintAPIToken_RejectsUnknownScope keeps the error from the schema
// CHECK constraint from being the user's first signal — the handler
// returns a clearer 400 up front.
func TestMintAPIToken_RejectsUnknownScope(t *testing.T) {
	t.Parallel()
	s, mgr, _ := usersTestSetup(t)
	if r := mgr.StartTrial(); !r.Success {
		t.Fatalf("StartTrial: %s", r.Message)
	}
	req := newAuthedRequest(http.MethodPost, APIVersionPrefix+"/tokens",
		[]byte(`{"name":"weird","scope":"superuser"}`), "admin")
	w := httptest.NewRecorder()
	s.handleAPITokens(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400; body=%s", w.Code, w.Body.String())
	}
}
