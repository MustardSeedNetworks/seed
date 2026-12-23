package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/passkey"
	"github.com/MustardSeedNetworks/roots/pkg/password"
	"github.com/MustardSeedNetworks/roots/pkg/recovery"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
)

// deletedConfigAdminServer is a claimed install whose config admin ("admin")
// another admin deleted.
func deletedConfigAdminServer(t *testing.T) (*Server, *database.DB) {
	t.Helper()
	s, _, db := usersTestSetup(t)
	cfg := config.DefaultConfig()
	cfg.Auth.DefaultUsername = "admin"
	cfg.Auth.DefaultPasswordHash = "$argon2id$claimed"
	s.config = cfg
	s.configPath = filepath.Join(t.TempDir(), "config.json")
	s.passkeyCeremonies = passkey.NewStore()
	s.passkeyGrants = recovery.NewGrants()
	s.authMgr.SetUserStore(database.NewUserStoreAdapter(db))
	s.loginLimiter = newLoginLimiter()

	if _, err := db.CreateUser(t.Context(), "other", "$argon2id$other", roles.Admin); err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteUser(t.Context(), "admin"); err != nil {
		t.Fatal(err)
	}
	return s, db
}

// A restart must not bring back an admin another admin deleted, with the old
// password still in the config copy.
func TestRestartDoesNotRestoreDeletedAdmin(t *testing.T) {
	s, db := deletedConfigAdminServer(t)

	s.restoreBootstrapAdmin(t.Context(), s.config, database.NewUserStoreAdapter(db))

	if u, err := db.GetUser(t.Context(), "admin"); !errors.Is(err, users.ErrUserNotFound) {
		t.Fatalf("deleted admin came back after restart: %+v (err %v)", u, err)
	}
}

// Recovery proves control of the host, so it restores the config admin as an
// active admin even when that account was deleted: the operator who lost every
// other admin's password must come out with one that signs in.
func TestRecoveryRestoresDeletedConfigAdmin(t *testing.T) {
	s, db := deletedConfigAdminServer(t)
	s.auditLog = app.NewAuditLog(s.persistence)
	const newPassword = "quokka lantern orbit marmalade thistle"

	dir := t.TempDir()
	var err error
	if s.recovery, err = newRecovery(dir); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, recoveryDirName, "recover"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	window, _ := pollRecovery(s.recovery)
	token, err := os.ReadFile(window.Path)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(recovery.CompleteRequest{Token: strings.TrimSpace(string(token)), Password: newPassword})
	w := httptest.NewRecorder()
	s.handleRecoveryComplete(w,
		httptest.NewRequest(http.MethodPost, "/api/v1/recovery/complete", bytes.NewReader(body)))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d (body %s)", w.Code, w.Body.String())
	}

	u, err := db.GetUser(t.Context(), "admin")
	if err != nil {
		t.Fatalf("recovery left no admin account: %v", err)
	}
	if u.Role != roles.Admin || !u.IsActive {
		t.Errorf("recovered account: role %q active %v, want active admin", u.Role, u.IsActive)
	}
	if ok, verr := password.Verify(u.PasswordHash, newPassword); verr != nil || !ok {
		t.Errorf("recovered account does not take the new password (ok %v, err %v)", ok, verr)
	}
	if err = s.authMgr.VerifyPasswordOnly(t.Context(), "admin", newPassword); err != nil {
		t.Errorf("sign-in after recovery: %v", err)
	}

	rows := auditRows(t, db)
	if len(rows) != 1 || rows[0].action != auditPasswordRecovered || rows[0].user != "" || rows[0].id != "admin" {
		t.Fatalf("audit rows = %+v, want one recovery of admin with no user", rows)
	}
	wantContains(t, "after", rows[0].after, `"passwordChanged":true`)
	if strings.Contains(rows[0].after, newPassword) {
		t.Error("the audit row carries the new password")
	}
}
