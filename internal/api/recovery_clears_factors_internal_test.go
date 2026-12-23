package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/passkey"
	"github.com/MustardSeedNetworks/roots/pkg/recovery"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/identity/mfa"
)

// Recovery replaces the admin's password, clears TOTP (enrolled and staged)
// and passkeys in the same write, and ends every session: tokens minted
// before it, access and refresh, stop validating.
func TestRecoveryClearsFactorsAndEndsSessions(t *testing.T) {
	s, _, db := usersTestSetup(t)
	ctx := t.Context()
	cfg := config.DefaultConfig()
	cfg.Auth.DefaultUsername = "admin"
	cfg.Auth.DefaultPasswordHash = "$argon2id$claimed"
	s.config = cfg
	s.configPath = filepath.Join(t.TempDir(), "config.json")
	s.passkeyCeremonies = passkey.NewStore()
	s.passkeyGrants = recovery.NewGrants()
	s.authMgr.SetUserStore(database.NewUserStoreAdapter(db))
	s.loginLimiter = newLoginLimiter()

	admin, err := db.GetUser(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if err = db.EnrolTOTP(ctx, "admin", "JBSWY3DPEHPK3PXP"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.AddWebAuthnCredential(ctx, admin.ID,
		mfa.WebAuthnCredential{CredentialID: []byte("old"), Record: []byte("{}")}); err != nil {
		t.Fatal(err)
	}
	insertToken(t, db, "admin")
	before := s.TestSession(t, "admin")

	dir := t.TempDir()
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

	body, _ := json.Marshal(recovery.CompleteRequest{
		Token: strings.TrimSpace(string(token)), Password: "quokka lantern orbit marmalade thistle",
	})
	w := httptest.NewRecorder()
	s.handleRecoveryComplete(
		w,
		httptest.NewRequest(http.MethodPost, "/api/v1/recovery/complete", bytes.NewReader(body)),
	)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d (body %s)", w.Code, w.Body.String())
	}

	if secret, enabled, _ := db.GetTOTP(ctx, "admin"); secret != "" || enabled {
		t.Errorf("TOTP survived recovery: secret %q enabled %v", secret, enabled)
	}
	if creds, _ := db.ListWebAuthnCredentials(ctx, admin.ID); len(creds) != 0 {
		t.Errorf("passkeys survived recovery: %d", len(creds))
	}
	if hasToken(t, db, "admin") {
		t.Error("an API token survived recovery")
	}
	if _, err = s.sessions.Authenticate(before.Access); err == nil {
		t.Error("an access token minted before recovery still validates")
	}
	if _, err = s.sessions.Refresh(before.Refresh); err == nil {
		t.Error("a refresh token minted before recovery still refreshes")
	}
}
