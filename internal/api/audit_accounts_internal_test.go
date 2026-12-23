package api

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/identity/mfa"
	"github.com/MustardSeedNetworks/seed/internal/identity/tokens"
	"github.com/MustardSeedNetworks/seed/internal/license"
)

type auditRow struct {
	action, user, kind, id, before, after string
}

func auditRows(t *testing.T, db *database.DB) []auditRow {
	t.Helper()
	rows, err := db.Query(t.Context(), `SELECT action, COALESCE(user, ''), resource_type, resource_id,
		COALESCE(old_value_json, ''), COALESCE(new_value_json, '') FROM audit_log ORDER BY id`)
	if err != nil {
		t.Fatalf("read audit log: %v", err)
	}
	defer func() { _ = rows.Close() }()
	var out []auditRow
	for rows.Next() {
		var row auditRow
		if err = rows.Scan(&row.action, &row.user, &row.kind, &row.id, &row.before, &row.after); err != nil {
			t.Fatalf("scan audit row: %v", err)
		}
		if strings.Contains(row.before+row.after, auditSecret) {
			t.Errorf("audit row %s carries the password: before=%s after=%s", row.action, row.before, row.after)
		}
		out = append(out, row)
	}
	if err = rows.Err(); err != nil {
		t.Fatalf("audit rows: %v", err)
	}
	return out
}

// lastAudit is the newest row, which must be action on kind/id by the admin.
func lastAudit(t *testing.T, db *database.DB, action, kind, id string) auditRow {
	t.Helper()
	rows := auditRows(t, db)
	if len(rows) == 0 {
		t.Fatalf("no audit row for %s", action)
	}
	row := rows[len(rows)-1]
	if row.action != action || row.user != "admin" || row.kind != kind || row.id != id {
		t.Fatalf("audit row = %s by %q on %s/%s, want %s by \"admin\" on %s/%s",
			row.action, row.user, row.kind, row.id, action, kind, id)
	}
	return row
}

func serveStepUp(t *testing.T, s *Server, method, path, body string, want int) *httptest.ResponseRecorder {
	t.Helper()
	req := withStepUp(t, s, authedRequest(t, s, method, path, "admin", body))
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	if w.Code != want {
		t.Fatalf("%s %s: %d, want %d: %s", method, path, w.Code, want, w.Body.String())
	}
	return w
}

func wantContains(t *testing.T, side, got string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(got, part) {
			t.Errorf("%s = %s, want it to contain %s", side, got, part)
		}
	}
}

func TestAccountChangesAreAudited(t *testing.T) {
	s, db := ssoGateServerWithDB(t)

	serveStepUp(t, s, http.MethodPost, "/api/v1/users",
		`{"username":"dana","password":"`+auditSecret+`","role":"viewer"}`, http.StatusCreated)
	row := lastAudit(t, db, "auth.user.created", "user", "dana")
	if row.before != "" {
		t.Errorf("a new account has a before value: %s", row.before)
	}
	wantContains(t, "after", row.after, `"username":"dana"`, `"role":"viewer"`)

	serveStepUp(t, s, http.MethodPatch, "/api/v1/users/dana",
		`{"password":"`+auditSecret+`-2","role":"operator"}`, http.StatusOK)
	row = lastAudit(t, db, "auth.user.updated", "user", "dana")
	wantContains(t, "before", row.before, `"role":"viewer"`)
	wantContains(t, "after", row.after, `"role":"operator"`, `"passwordChanged":true`)

	serveStepUp(t, s, http.MethodPut, "/api/v1/users/dana/sso-identity",
		`{"issuer":"https://idp.example.test/","subject":"dana-sub"}`, http.StatusOK)
	row = lastAudit(t, db, "auth.sso.identity_updated", "user", "dana")
	wantContains(t, "after", row.after, `"ssoSubject":"dana-sub"`)

	serveStepUp(t, s, http.MethodDelete, "/api/v1/users/dana", "", http.StatusNoContent)
	row = lastAudit(t, db, "auth.user.deleted", "user", "dana")
	wantContains(t, "before", row.before, `"username":"dana"`)
	if row.after != "" {
		t.Errorf("a deleted account has an after value: %s", row.after)
	}
}

// A password and a role in one request are one change: refused, it leaves no
// audit record; accepted, it leaves one that names both.
func TestAnAccountUpdateIsAuditedAsOneChange(t *testing.T) {
	s, db := ssoGateServerWithDB(t)
	for _, refused := range []string{`{"password":"` + auditSecret + `","role":"owner"}`, `{"role":"owner"}`} {
		serveStepUp(t, s, http.MethodPatch, "/api/v1/users/viewer", refused, http.StatusBadRequest)
		if got := len(auditRows(t, db)); got != 0 {
			t.Errorf("the refused update wrote %d audit rows, want none", got)
		}
	}

	serveStepUp(t, s, http.MethodPatch, "/api/v1/users/viewer",
		`{"password":"`+auditSecret+`","role":"operator"}`, http.StatusOK)
	row := lastAudit(t, db, "auth.user.updated", "user", "viewer")
	wantContains(t, "before", row.before, `"role":"viewer"`)
	wantContains(t, "after", row.after, `"role":"operator"`, `"passwordChanged":true`)
	if got := len(auditRows(t, db)); got != 1 {
		t.Errorf("the update wrote %d audit rows, want 1", got)
	}
}

func TestTokenChangesAreAudited(t *testing.T) {
	s, db := ssoGateServerWithDB(t)
	w := serveStepUp(t, s, http.MethodPost, "/api/v1/tokens", `{"name":"ci","scope":"viewer"}`, http.StatusCreated)
	var minted MintTokenResponse
	if err := json.Unmarshal(w.Body.Bytes(), &minted); err != nil {
		t.Fatal(err)
	}
	created := lastAudit(t, db, "auth.token.created", "token", minted.ID)
	wantContains(t, "after", created.after, `"name":"ci"`, `"scope":"viewer"`, minted.Prefix)

	serveStepUp(t, s, http.MethodDelete, "/api/v1/tokens/"+minted.ID, "", http.StatusNoContent)
	revoked := lastAudit(t, db, "auth.token.revoked", "token", minted.ID)
	wantContains(t, "after", revoked.after, `"revokedAt"`)
	if strings.Contains(revoked.before, `"revokedAt"`) {
		t.Errorf("before = %s, want the token still active", revoked.before)
	}
	for _, row := range []auditRow{created, revoked} {
		for _, secret := range []string{minted.Token, tokens.Hash(minted.Token)} {
			if strings.Contains(row.before+row.after, secret) {
				t.Errorf("audit row %s carries the token or its hash", row.action)
			}
		}
	}
}

func TestSecondFactorChangesAreAudited(t *testing.T) {
	s, db := ssoGateServerWithDB(t)
	// The code is accepted only in the session that began the enrolment.
	browser := newBrowsers(s)
	w := serveRouted(s, withStepUp(t, s, browser.request(t, http.MethodPost, "/api/v1/auth/totp/setup", "admin", "")))
	if w.Code != http.StatusOK {
		t.Fatalf("totp setup = %d: %s", w.Code, w.Body)
	}
	if rows := auditRows(t, db); len(rows) != 0 {
		t.Errorf("an unfinished enrolment wrote %d audit rows, want none", len(rows))
	}
	var setup TOTPSetupResponse
	if err := json.Unmarshal(w.Body.Bytes(), &setup); err != nil {
		t.Fatal(err)
	}
	code, err := totp.GenerateCode(setup.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	w = serveRouted(s, browser.request(t, http.MethodPost, "/api/v1/auth/totp/verify", "admin", `{"code":"`+code+`"}`))
	if w.Code != http.StatusOK {
		t.Fatalf("totp verify = %d: %s", w.Code, w.Body)
	}
	row := lastAudit(t, db, auditMFAUpdated, "user", "admin")
	wantContains(t, "before", row.before, `"totpEnabled":false`)
	wantContains(t, "after", row.after, `"totpEnabled":true`)
	if strings.Contains(row.before+row.after, setup.Secret) {
		t.Error("the audit row carries the TOTP secret")
	}
}

func TestRemovingAPasskeyIsAudited(t *testing.T) {
	s, db := ssoGateServerWithDB(t)
	admin, err := db.GetUser(t.Context(), "admin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.AddWebAuthnCredential(t.Context(), admin.ID, mfa.WebAuthnCredential{
		CredentialID: []byte("key"), Name: "Laptop", Record: []byte("{}"),
	}); err != nil {
		t.Fatal(err)
	}
	id := base64.RawURLEncoding.EncodeToString([]byte("key"))
	serveStepUp(t, s, http.MethodDelete, "/api/v1/auth/webauthn/credentials/"+id, "", http.StatusNoContent)
	row := lastAudit(t, db, auditMFAUpdated, "user", "admin")
	wantContains(t, "before", row.before, `"webauthnCredentialCount":1`)
	wantContains(t, "after", row.after, `"webauthnCredentialCount":0`)
}

func TestChangingYourOwnPasswordIsAudited(t *testing.T) {
	s, db := stepUpServer(t)
	w := changeOwnPassword(t, newBrowsers(s), "admin", newPassphrase, stepUpPassword)
	if w.Code != http.StatusOK {
		t.Fatalf("password change = %d: %s", w.Code, w.Body)
	}
	row := lastAudit(t, db, "auth.user.updated", "user", "admin")
	wantContains(t, "after", row.after, `"passwordChanged":true`)
	for _, secret := range []string{newPassphrase, stepUpPassword, passwordHash(t, db, "admin")} {
		if strings.Contains(row.before+row.after, secret) {
			t.Error("the audit row carries a password or its hash")
		}
	}
}

// The CLI changes the licence while the daemon runs, so the next start records
// it, once.
func TestALicenceChangeIsAuditedAtTheNextStart(t *testing.T) {
	db, err := database.Open(dbtest.Path(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	dir := t.TempDir()
	start := func() {
		s := &Server{licenseDir: dir, persist: app.NewPersistence(db)}
		s.initLicense()
		s.auditLicense(t.Context())
	}

	start()
	if rows := auditRows(t, db); len(rows) != 0 {
		t.Fatalf("a fresh Free install wrote %d audit rows, want none", len(rows))
	}
	mgr, err := license.NewManagerWithDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if res := mgr.StartTrial(); !res.Success {
		t.Fatalf("start trial: %s", res.Message)
	}
	start()
	start()
	rows := auditRows(t, db)
	if len(rows) != 1 || rows[0].action != "license.changed" || rows[0].user != "" {
		t.Fatalf("audit rows = %+v, want one license.changed with no user", rows)
	}
	wantContains(t, "before", rows[0].before, `"tier":"Free"`)
	wantContains(t, "after", rows[0].after, `"tier":"Pro"`, `"trial":true`)
}
