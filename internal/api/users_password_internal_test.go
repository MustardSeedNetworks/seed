// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/tokens"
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

// changeOwnPassword sends POST /auth/password from user's browser session.
func changeOwnPassword(t *testing.T, ss *browsers, user, next, current string) *httptest.ResponseRecorder {
	t.Helper()
	b, err := json.Marshal(PasswordChangeRequest{CurrentPassword: current, NewPassword: next})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return serveRouted(ss.s, ss.request(t, http.MethodPost, "/api/v1/auth/password", user, string(b)))
}

func resetBody(t *testing.T, next string) string {
	t.Helper()
	b, err := json.Marshal(UpdateUserRequest{Password: next})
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
// wrong one counts toward the lock, and a missing one counts nothing. A wrong
// one is permission_denied on password and a weak new one invalid input on
// newPassword, the fields the shared account screen reads.
func TestSelfPasswordChangeNeedsTheCurrentPassword(t *testing.T) {
	const wrong = "not my password at all"
	cases := []selfChangeCase{
		{"missing current", "oper", newPassphrase, "", false, http.StatusBadRequest, "currentPassword", 0},
		{"wrong current", "oper", newPassphrase, wrong, false, http.StatusForbidden, "password", 1},
		{"correct current", "oper", newPassphrase, stepUpPassword, false, http.StatusOK, "", 0},
		{"admin's own needs it too", "admin", newPassphrase, "", false, http.StatusBadRequest, "currentPassword", 0},
		{"admin's own with correct current", "admin", newPassphrase, stepUpPassword, false, http.StatusOK, "", 0},
		// A locked account refuses every check before it counts, as sign-in does.
		{"locked account", "oper", newPassphrase, stepUpPassword, true, http.StatusForbidden, "password", 0},
		{"weak new password", "oper", weakPassword, stepUpPassword, false, http.StatusBadRequest, "newPassword", 0},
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

	w := changeOwnPassword(t, newBrowsers(s), tc.user, tc.next, tc.current)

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

// insertToken gives owner an API token.
func insertToken(t *testing.T, db *database.DB, owner string) {
	t.Helper()
	rec, _, err := tokens.New(owner, "ci", roles.Admin)
	if err != nil {
		t.Fatal(err)
	}
	if err = database.NewAPITokenRepository(db).Insert(t.Context(), rec); err != nil {
		t.Fatalf("insert %s's token: %v", owner, err)
	}
}

// hasToken reports whether owner has an API token in force.
func hasToken(t *testing.T, db *database.DB, owner string) bool {
	t.Helper()
	rows, err := database.NewAPITokenRepository(db).ListByOwner(t.Context(), owner)
	if err != nil {
		t.Fatalf("list %s's tokens: %v", owner, err)
	}
	return slices.ContainsFunc(rows, func(rec tokens.Record) bool { return rec.RevokedAt.IsZero() })
}

// TestPasswordChangeRevokesTokensOnlyWhenAsked: a new password leaves the
// caller's API tokens working unless the change asks to revoke them, a refused
// change revokes nothing, and nobody else's tokens are touched. Each revoked
// token is an audit record of its own.
func TestPasswordChangeRevokesTokensOnlyWhenAsked(t *testing.T) {
	tests := []struct {
		name       string
		body       PasswordChangeRequest
		wantStatus int
		wantKept   bool
	}{
		{
			name:       "not asked",
			body:       PasswordChangeRequest{CurrentPassword: stepUpPassword, NewPassword: newPassphrase},
			wantStatus: http.StatusOK, wantKept: true,
		},
		{
			name: "asked",
			body: PasswordChangeRequest{
				CurrentPassword: stepUpPassword, NewPassword: newPassphrase, RevokeAPITokens: true,
			},
			wantStatus: http.StatusOK,
		},
		{
			name: "asked with a wrong password",
			body: PasswordChangeRequest{
				CurrentPassword: "not the password", NewPassword: newPassphrase, RevokeAPITokens: true,
			},
			wantStatus: http.StatusForbidden, wantKept: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, db := stepUpServer(t)
			insertToken(t, db, "oper")
			insertToken(t, db, "admin")
			var audited []string
			s.auditLog = func(_ context.Context, rec app.AuditRecord) error {
				if rec.Action == AuditPATRevoked {
					audited = append(audited, rec.ResourceID)
				}
				return nil
			}
			body, err := json.Marshal(tt.body)
			if err != nil {
				t.Fatal(err)
			}
			ss := newBrowsers(s)
			w := serveRouted(s, ss.request(t, http.MethodPost, "/api/v1/auth/password", "oper", string(body)))
			if w.Code != tt.wantStatus {
				t.Fatalf("POST /auth/password = %d, want %d: %s", w.Code, tt.wantStatus, w.Body)
			}
			if kept := hasToken(t, db, "oper"); kept != tt.wantKept {
				t.Errorf("the caller's token in force = %v, want %v", kept, tt.wantKept)
			}
			if !hasToken(t, db, "admin") {
				t.Error("another user's token was revoked")
			}
			if wantAudited := !tt.wantKept; (len(audited) == 1) != wantAudited {
				t.Errorf("audited revocations = %v, want one: %v", audited, wantAudited)
			}
		})
	}
}

// TestSelfPasswordChangeKeepsOnlyTheCallersSession: the change ends every
// other session of the account, hands the caller a new one, and is an
// auth.password_changed record (F-100).
func TestSelfPasswordChangeKeepsOnlyTheCallersSession(t *testing.T) {
	s, _ := stepUpServer(t)
	otherDevice := s.TestSession(t, "oper")
	ss := newBrowsers(s)

	var w *httptest.ResponseRecorder
	records := captureLogs(t, func() {
		w = changeOwnPassword(t, ss, "oper", newPassphrase, stepUpPassword)
	})
	if w.Code != http.StatusOK {
		t.Fatalf("POST /auth/password = %d: %s", w.Code, w.Body)
	}
	if !hasEvent(records, "auth.password_changed", "oper") {
		t.Errorf("no auth.password_changed record for oper in %v", records)
	}
	var resp PasswordChangeResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil || !resp.SignedIn {
		t.Errorf("response = %s (%v), want signedIn", w.Body, err)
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

func hasEvent(records []map[string]any, event, username string) bool {
	for _, r := range records {
		if r["event"] == event && r["username"] == username {
			return true
		}
	}
	return false
}

// TestPatchRefusesYourOwnPassword: PATCH /users/{u} is an administrator's
// reset of someone else's password. Your own goes through /auth/password,
// which asks for the current one, so PATCH refuses it before changing
// anything, an administrator's included.
func TestPatchRefusesYourOwnPassword(t *testing.T) {
	for _, user := range []string{"oper", "admin"} {
		t.Run(user, func(t *testing.T) {
			s, db := stepUpServer(t)
			ss := newBrowsers(s)
			before := passwordHash(t, db, user)
			w := changePassword(t, ss, user, user, resetBody(t, newPassphrase), adminStepUp(t, ss))
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", w.Code, w.Body)
			}
			if b := decodeErr(t, w); b.Field != "password" {
				t.Errorf("field = %q, want password", b.Field)
			}
			if passwordHash(t, db, user) != before {
				t.Error("the password changed")
			}
		})
	}
}

// TestAdministratorCanLowerTheirOwnRole: the change is answered with the
// account as it now is, though the caller no longer has the role it was made with.
func TestAdministratorCanLowerTheirOwnRole(t *testing.T) {
	s, db := heldServer(t)
	ss := newBrowsers(s)
	body := jsonBody(t, UpdateUserRequest{Role: roles.Operator})
	w := serveRouted(s, withStepUp(t, s, ss.request(t, http.MethodPatch, "/api/v1/users/admin", "admin", body)))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", w.Code, w.Body)
	}
	u, err := db.GetUser(t.Context(), "admin")
	if err != nil || u.Role != roles.Operator {
		t.Errorf("role = %v (%v), want operator", u, err)
	}
	if !signedIn(t, s, ss.tokens["admin"]) {
		t.Error("the change ended the caller's session")
	}
}

// TestAdminPasswordResetNeedsAStepUp: an administrator setting another user's
// password confirms with their own password first; no current password of
// the target is asked. The target's sessions end and the admin's stays.
func TestAdminPasswordResetNeedsAStepUp(t *testing.T) {
	s, db := stepUpServer(t)
	ss := newBrowsers(s)
	before := passwordHash(t, db, "oper")
	body := resetBody(t, newPassphrase)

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
// session to re-confirm, so neither a change of your own nor a reset is
// accepted.
func TestPasswordChangeRefusesAPITokens(t *testing.T) {
	s, db := stepUpServer(t)
	before := map[string]string{"admin": passwordHash(t, db, "admin"), "oper": passwordHash(t, db, "oper")}

	own, _ := json.Marshal(PasswordChangeRequest{CurrentPassword: stepUpPassword, NewPassword: newPassphrase})
	w := httptest.NewRecorder()
	s.handleChangePassword(w, newAuthedRequest(http.MethodPost, "/api/v1/auth/password", own, "admin"))
	if w.Code != http.StatusForbidden {
		t.Errorf("own change = %d, want 403: %s", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	s.handleUserUpdate(w, newAuthedRequest(http.MethodPatch, "/api/v1/users/oper",
		[]byte(resetBody(t, newPassphrase)), "admin"), "oper")
	if w.Code != http.StatusForbidden {
		t.Errorf("reset = %d, want 403: %s", w.Code, w.Body)
	}
	for user, hash := range before {
		if passwordHash(t, db, user) != hash {
			t.Errorf("%s's password changed", user)
		}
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

// TestOwnPasswordChangeRefusesASingleSignOnAccount: an account single sign-on
// created has no password here; it changes it at its identity provider.
func TestOwnPasswordChangeRefusesASingleSignOnAccount(t *testing.T) {
	s, _, c := ssoStepUpServer(t)
	b, err := json.Marshal(PasswordChangeRequest{CurrentPassword: "anything", NewPassword: newPassphrase})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	w := c.do(t, http.MethodPost, "/api/v1/auth/password", string(b))
	if w.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409: %s", w.Code, w.Body)
	}
	if signedIn(t, s, c.token) != true {
		t.Error("the refusal ended the session")
	}
}
