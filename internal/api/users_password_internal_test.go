// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/database"
)

const newPassphrase = "tractor-lantern-quarry-9Wd!"

// changePassword sends PATCH /users/{target} from user's browser session with
// the given body and, when not empty, a step-up token.
func changePassword(t *testing.T, ss *browsers, user, target, body, stepUpToken string) *httptest.ResponseRecorder {
	t.Helper()
	req := ss.request(t, http.MethodPatch, "/api/v1/users/"+target, user, body)
	if stepUpToken != "" {
		req.Header.Set(stepUpHeader, stepUpToken)
	}
	return serveRouted(ss.s, req)
}

func passwordBody(t *testing.T, next, current string) string {
	t.Helper()
	b, err := json.Marshal(UpdateUserRequest{Password: next, CurrentPassword: current})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(b)
}

func passwordHash(t *testing.T, db *database.DB, user string) string {
	t.Helper()
	u, err := db.GetUser(t.Context(), user)
	if err != nil {
		t.Fatalf("get %s: %v", user, err)
	}
	return u.PasswordHash
}

func failedAttempts(t *testing.T, db *database.DB, user string) int {
	t.Helper()
	u, err := db.GetUser(t.Context(), user)
	if err != nil {
		t.Fatalf("get %s: %v", user, err)
	}
	return u.FailedAttempts
}

// selfChangeCase is one self password change: who, the new and the
// re-entered current password, whether the account starts locked, and what
// should come back.
type selfChangeCase struct {
	name         string
	user         string
	next         string
	current      string
	locked       bool
	wantStatus   int
	wantField    string
	wantFailures int
}

// TestSelfPasswordChangeNeedsTheCurrentPassword (D-SEED-163): a session alone
// cannot change its own password. Only the right current password does, a
// wrong one counts toward the lock, and a missing one counts nothing.
func TestSelfPasswordChangeNeedsTheCurrentPassword(t *testing.T) {
	const wrong = "not my password at all"
	cases := []selfChangeCase{
		{"missing current", "oper", newPassphrase, "", false, http.StatusBadRequest, "currentPassword", 0},
		{"wrong current", "oper", newPassphrase, wrong, false, http.StatusForbidden, "currentPassword", 1},
		{"correct current", "oper", newPassphrase, stepUpPassword, false, http.StatusOK, "", 0},
		{"admin's own needs it too", "admin", newPassphrase, "", false, http.StatusBadRequest, "currentPassword", 0},
		{"admin's own with correct current", "admin", newPassphrase, stepUpPassword, false, http.StatusOK, "", 0},
		// A locked account refuses every check before it counts, as sign-in does.
		{"locked account", "oper", newPassphrase, stepUpPassword, true, http.StatusForbidden, "currentPassword", 0},
		{"weak new password", "oper", weakPassword, stepUpPassword, false, http.StatusBadRequest, "password", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { runSelfChange(t, tc) })
	}
}

func runSelfChange(t *testing.T, tc selfChangeCase) {
	t.Helper()
	s, db := stepUpServer(t)
	if tc.locked {
		if locked, err := db.RecordLoginFailure(t.Context(), tc.user, 1, time.Hour); err != nil || !locked {
			t.Fatalf("lock %s: %v, %v", tc.user, locked, err)
		}
	}
	before := passwordHash(t, db, tc.user)
	beforeFailures := failedAttempts(t, db, tc.user)

	w := changePassword(t, newBrowsers(s), tc.user, tc.user, passwordBody(t, tc.next, tc.current), "")

	if w.Code != tc.wantStatus {
		t.Fatalf("status = %d, want %d: %s", w.Code, tc.wantStatus, w.Body)
	}
	if tc.wantField != "" {
		if b := decodeErr(t, w); b.Field != tc.wantField {
			t.Errorf("field = %q, want %q", b.Field, tc.wantField)
		}
	}
	if changed := passwordHash(t, db, tc.user) != before; changed != (tc.wantStatus == http.StatusOK) {
		t.Errorf("hash changed = %v with status %d", changed, w.Code)
	}
	if got := failedAttempts(t, db, tc.user) - beforeFailures; got != tc.wantFailures {
		t.Errorf("failed attempts grew by %d, want %d", got, tc.wantFailures)
	}
}

// TestSelfPasswordChangeKeepsOnlyTheCallersSession: the change ends every
// other session of the account and hands the caller a new one.
func TestSelfPasswordChangeKeepsOnlyTheCallersSession(t *testing.T) {
	s, _ := stepUpServer(t)
	otherDevice := s.TestSession(t, "oper")
	ss := newBrowsers(s)

	w := changePassword(t, ss, "oper", "oper", passwordBody(t, newPassphrase, stepUpPassword), "")
	if w.Code != http.StatusOK {
		t.Fatalf("PATCH /users/oper = %d: %s", w.Code, w.Body)
	}

	if signedIn(t, s, otherDevice.Access) {
		t.Error("the other device's session still admits a request")
	}
	if _, err := s.sessions.Refresh(otherDevice.Refresh); err == nil {
		t.Error("the other device's refresh token still refreshes")
	}
	if signedIn(t, s, ss.tokens["oper"]) {
		t.Error("the caller's old access token still admits a request")
	}
	access, ok := cookiesOf(w)[CookieAccess]
	if !ok || access.Value == "" {
		t.Fatal("the response set no new access cookie")
	}
	if !signedIn(t, s, access.Value) {
		t.Error("the caller's new session does not admit a request")
	}
}

// TestSelfPasswordChangeKeepsTheCallerSignedInWhenTheRestFails: the password
// is written before the role, so a bad role in the same request still hands
// the caller their new session.
func TestSelfPasswordChangeKeepsTheCallerSignedInWhenTheRestFails(t *testing.T) {
	s, db := stepUpServer(t)
	ss := newBrowsers(s)
	before := passwordHash(t, db, "admin")
	body := `{"password":"` + newPassphrase + `","currentPassword":"` + stepUpPassword + `","role":"bogus"}`

	w := changePassword(t, ss, "admin", "admin", body, adminStepUp(t, ss))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for the role: %s", w.Code, w.Body)
	}
	if passwordHash(t, db, "admin") == before {
		t.Fatal("the password was not changed")
	}
	access, ok := cookiesOf(w)[CookieAccess]
	if !ok || !signedIn(t, s, access.Value) {
		t.Error("the caller was left without a working session")
	}
}

// TestAdminPasswordResetNeedsAStepUp: an administrator setting another user's
// password confirms with their own password first; no current password of
// the target is asked. The target's sessions end and the admin's stays.
func TestAdminPasswordResetNeedsAStepUp(t *testing.T) {
	s, db := stepUpServer(t)
	ss := newBrowsers(s)
	before := passwordHash(t, db, "oper")
	body := passwordBody(t, newPassphrase, "")

	if w := changePassword(t, ss, "admin", "oper", body, ""); !isStepUpRefusal(t, w) {
		t.Fatalf("no step-up: %d %s, want the step-up refusal", w.Code, w.Body)
	}
	if w := changePassword(t, ss, "admin", "oper", body, "made-up"); !isStepUpRefusal(t, w) {
		t.Fatalf("unknown token: %d %s, want the step-up refusal", w.Code, w.Body)
	}
	if passwordHash(t, db, "oper") != before {
		t.Fatal("a refused reset changed the password")
	}

	oper := s.TestSession(t, "oper")
	w := changePassword(t, ss, "admin", "oper", body, adminStepUp(t, ss))
	if w.Code != http.StatusOK {
		t.Fatalf("reset with step-up = %d: %s", w.Code, w.Body)
	}
	if passwordHash(t, db, "oper") == before {
		t.Error("the reset did not change the password")
	}
	if signedIn(t, s, oper.Access) {
		t.Error("oper's session survived the reset")
	}
	if !signedIn(t, s, ss.tokens["admin"]) {
		t.Error("the administrator's own session ended")
	}
	if failedAttempts(t, db, "oper") != 0 {
		t.Error("the reset counted against oper's lock")
	}

	// A reset of no such user, once confirmed, is a 404 and not a 500. Each
	// reset spends its token, so this one needs its own.
	w = changePassword(t, ss, "admin", "ghost", body, adminStepUp(t, ss))
	assertUserRefusal(t, w, http.StatusNotFound, apierr.NotFound)
}

// TestPasswordChangeRefusesAPITokens: without a browser session there is no
// session to re-confirm, so neither a self change nor a reset is accepted.
func TestPasswordChangeRefusesAPITokens(t *testing.T) {
	for _, target := range []string{"oper", "admin"} {
		t.Run(target, func(t *testing.T) {
			s, db := stepUpServer(t)
			before := passwordHash(t, db, target)
			body := []byte(passwordBody(t, newPassphrase, stepUpPassword))
			w := httptest.NewRecorder()
			s.handleUserUpdate(w, newAuthedRequest(http.MethodPatch, "/api/v1/users/"+target, body, "admin"), target)
			if w.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403: %s", w.Code, w.Body)
			}
			if passwordHash(t, db, target) != before {
				t.Error("the password changed")
			}
		})
	}
}

// adminStepUp gets a step-up token in the administrator's browser session.
func adminStepUp(t *testing.T, ss *browsers) string {
	t.Helper()
	body, _ := json.Marshal(StepUpRequest{Password: stepUpPassword})
	w := serveRouted(ss.s, ss.request(t, http.MethodPost, "/api/v1/auth/step-up", "admin", string(body)))
	if w.Code != http.StatusOK {
		t.Fatalf("admin step-up = %d: %s", w.Code, w.Body)
	}
	var resp StepUpResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode step-up: %v", err)
	}
	return resp.Token
}
