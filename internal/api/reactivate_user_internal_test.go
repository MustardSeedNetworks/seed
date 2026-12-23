// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
)

// Setting isActive true on a deactivated account reactivates it, for an
// admin only. Before, the handler applied only isActive false and answered
// 200 to true without changing anything.
func TestUserReactivation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		caller     string
		target     string
		deactivate bool
		wantCode   int
		wantActive bool
	}{
		{"admin reactivates", "admin", "operator1", true, http.StatusOK, true},
		{"operator refused", "operator1", "viewer1", true, http.StatusForbidden, false},
		{"viewer refused", "viewer1", "operator1", true, http.StatusForbidden, false},
		{"non-admin self refused", "operator1", "operator1", true, http.StatusForbidden, false},
		{"already active is a no-op", "admin", "operator1", false, http.StatusOK, true},
		{"unknown user", "admin", "ghost", false, http.StatusNotFound, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, db := reactivationServer(t, tc.target, tc.deactivate)
			before, _ := db.GetUser(t.Context(), tc.target)

			body, _ := json.Marshal(map[string]bool{"isActive": true})
			w := httptest.NewRecorder()
			s.handleUserUpdate(
				w,
				newSteppedUpRequest(
					t,
					s,
					http.MethodPatch,
					APIVersionPrefix+"/users/"+tc.target,
					body,
					tc.caller,
				),
				tc.target,
			)
			if w.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d; body=%s", w.Code, tc.wantCode, w.Body.String())
			}
			if before == nil {
				return
			}
			after, err := db.GetUser(t.Context(), tc.target)
			if err != nil {
				t.Fatal(err)
			}
			if after.IsActive != tc.wantActive {
				t.Errorf("active = %v, want %v", after.IsActive, tc.wantActive)
			}
			if tc.wantCode == http.StatusOK {
				assertReactivated(t, w, before, after)
			}
		})
	}
}

// reactivationServer is usersTestSetup with an operator and a viewer, target
// locked out and then deactivated when deactivate is set.
func reactivationServer(t *testing.T, target string, deactivate bool) (*Server, *database.DB) {
	t.Helper()
	s, mgr, db := usersTestSetup(t)
	if r := mgr.StartTrial(); !r.Success {
		t.Fatalf("StartTrial: %s", r.Message)
	}
	ctx := t.Context()
	for name, role := range map[string]string{"operator1": roles.Operator, "viewer1": roles.Viewer} {
		if _, err := db.CreateUser(ctx, name, "$2a$10$x", role); err != nil {
			t.Fatal(err)
		}
	}
	if !deactivate {
		return s, db
	}
	if _, err := db.RecordLoginFailure(ctx, target, 1, time.Hour); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ChangeUser(ctx, target, users.Change{Active: new(false)}); err != nil {
		t.Fatal(err)
	}
	return s, db
}

// assertReactivated checks an accepted reactivation: the response says
// active, sessions ended at deactivation stay ended, and the lockout the
// account built up does not greet it on return.
func assertReactivated(t *testing.T, w *httptest.ResponseRecorder, before, after *users.User) {
	t.Helper()
	var resp UserResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil || !resp.IsActive {
		t.Errorf("response isActive = %v (err %v), want true", resp.IsActive, err)
	}
	if after.TokenVersion != before.TokenVersion {
		t.Errorf("token version %d -> %d; reactivation must not revive or reissue sessions",
			before.TokenVersion, after.TokenVersion)
	}
	if after.FailedAttempts != 0 || after.LockedUntil != nil {
		t.Errorf("lockout survived reactivation: attempts %d, locked until %v",
			after.FailedAttempts, after.LockedUntil)
	}
}

// A reactivated account signs in again with its own password.
func TestReactivatedUserCanSignIn(t *testing.T) {
	s, db := stepUpServer(t)
	if _, err := db.ChangeUser(t.Context(), "oper", users.Change{Active: new(false)}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.identityUsers.Change(t.Context(), "oper", users.Change{Active: new(true)}); err != nil {
		t.Fatal(err)
	}

	body, err := json.Marshal(LoginRequest{Username: "oper", Password: stepUpPassword})
	if err != nil {
		t.Fatal(err)
	}
	w := serveRouted(s, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body)))
	if w.Code != http.StatusOK {
		t.Fatalf("login after reactivation = %d, want 200: %s", w.Code, w.Body)
	}
}
