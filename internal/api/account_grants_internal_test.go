// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
)

// grantCase is one change that grants access. body returns the request body
// for its nth attempt, so the fresh and the stale attempt do not collide.
type grantCase struct {
	name       string
	method     string
	path       func(n int) string
	body       func(n int) string
	wantStatus int
	// direct serves an API-token request straight to the handler.
	direct func(s *Server, w http.ResponseWriter, r *http.Request)
}

func jsonBody(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(b)
}

func grantCases(t *testing.T) []grantCase {
	t.Helper()
	viewer := func(n int) string { return []string{"viewer0", "viewer1", "viewer2"}[n] }
	return []grantCase{
		{
			name:   "create a user",
			method: http.MethodPost,
			path:   func(int) string { return "/api/v1/users" },
			body: func(n int) string {
				return jsonBody(t, CreateUserRequest{
					Username: []string{"new0", "new1", "new2"}[n], Password: newPassphrase, Role: roles.Viewer,
				})
			},
			wantStatus: http.StatusCreated,
			direct:     func(s *Server, w http.ResponseWriter, r *http.Request) { s.handleUsers(w, r) },
		},
		{
			name:       "raise a role",
			method:     http.MethodPatch,
			path:       func(n int) string { return "/api/v1/users/" + viewer(n) },
			body:       func(int) string { return `{"role":"operator"}` },
			wantStatus: http.StatusOK,
			direct: func(s *Server, w http.ResponseWriter, r *http.Request) {
				s.handleUserUpdate(w, r, "viewer0")
			},
		},
		{
			name:       "set another user's password",
			method:     http.MethodPatch,
			path:       func(int) string { return "/api/v1/users/oper" },
			body:       func(int) string { return passwordBody(t, newPassphrase, "") },
			wantStatus: http.StatusOK,
			direct: func(s *Server, w http.ResponseWriter, r *http.Request) {
				s.handleUserUpdate(w, r, "oper")
			},
		},
		{
			name:   "mint an API token",
			method: http.MethodPost,
			path:   func(int) string { return "/api/v1/tokens" },
			body: func(n int) string {
				return jsonBody(t, MintTokenRequest{Name: []string{"ci0", "ci1", "ci2"}[n], Scope: roles.Viewer})
			},
			wantStatus: http.StatusCreated,
			direct:     func(s *Server, w http.ResponseWriter, r *http.Request) { s.handleAPITokenMint(w, r) },
		},
	}
}

// TestAccountGrantsNeedAFreshStepUp (D-SEED-167): creating an account,
// raising a role, setting someone else's password and minting an API token
// each need a step-up an administrator spends on that one request. A missing
// or spent token is refused with the step-up prompt, and an API token cannot
// do any of them.
func TestAccountGrantsNeedAFreshStepUp(t *testing.T) {
	for _, tc := range grantCases(t) {
		t.Run(tc.name, func(t *testing.T) { runGrantCase(t, tc) })
	}
}

func runGrantCase(t *testing.T, tc grantCase) {
	t.Helper()
	s, db := stepUpServer(t)
	// Users and tokens beyond the first admin are Pro features.
	if res := s.licenseManager().StartTrial(); !res.Success {
		t.Fatalf("StartTrial: %s", res.Message)
	}
	for _, name := range []string{"viewer0", "viewer1", "viewer2"} {
		if _, err := db.CreateUser(t.Context(), name, "$2a$10$x", roles.Viewer); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}
	ss := newBrowsers(s)
	send := func(n int, token string) *httptest.ResponseRecorder {
		req := ss.request(t, tc.method, tc.path(n), "admin", tc.body(n))
		if token != "" {
			req.Header.Set(stepUpHeader, token)
		}
		return serveRouted(s, req)
	}

	if w := send(0, ""); !isStepUpRefusal(t, w) {
		t.Fatalf("no step-up: %d %s, want the step-up refusal", w.Code, w.Body)
	}
	token := adminStepUp(t, ss)
	if w := send(1, token); w.Code != tc.wantStatus {
		t.Fatalf("fresh step-up: %d %s, want %d", w.Code, w.Body, tc.wantStatus)
	}
	if w := send(2, token); !isStepUpRefusal(t, w) {
		t.Fatalf("spent step-up: %d %s, want the step-up refusal", w.Code, w.Body)
	}

	w := httptest.NewRecorder()
	tc.direct(s, w, newAuthedRequest(tc.method, tc.path(0), []byte(tc.body(0)), "admin"))
	if w.Code != http.StatusForbidden || decodeErr(t, w).Field == stepUpHeader {
		t.Errorf("API token: %d %s, want the browser-only refusal", w.Code, w.Body)
	}
}

// TestLoweringARoleNeedsNoStepUp: taking privilege away grants nothing, so it
// stays a plain admin action.
func TestLoweringARoleNeedsNoStepUp(t *testing.T) {
	s, _ := stepUpServer(t)
	w := serveRouted(s, newBrowsers(s).request(t, http.MethodPatch, "/api/v1/users/oper", "admin", `{"role":"viewer"}`))
	if w.Code != http.StatusOK {
		t.Fatalf("demote oper: %d %s", w.Code, w.Body)
	}
}
