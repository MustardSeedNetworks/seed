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
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/identity/mfa"
)

// A config reset over a kept database leaves the old admin row, factors and
// all. Claiming the daemon again must replace the password and clear that
// admin's TOTP and passkeys and end its sessions, in the same write: the new
// owner proved control of the host and must not inherit the old factors.
func TestSetupOverExistingAdminClearsFactors(t *testing.T) {
	t.Parallel()
	s, _, db := usersTestSetup(t)
	ctx := t.Context()
	cfg := config.DefaultConfig()
	cfg.Auth.DefaultUsername = "admin"
	cfg.Auth.DefaultPasswordHash = auth.SetupModePlaceholder
	s.config = cfg
	s.configPath = filepath.Join(t.TempDir(), "config.json")
	s.passkeyCeremonies = passkey.NewStore()
	s.passkeyGrants = recovery.NewGrants()
	s.updates = &updater{dir: t.TempDir()}

	admin, err := db.GetUser(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if err = db.SetTOTPSecret(ctx, "admin", "JBSWY3DPEHPK3PXP"); err != nil {
		t.Fatal(err)
	}
	if err = db.EnableTOTP(ctx, "admin"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.AddWebAuthnCredential(ctx, admin.ID,
		mfa.WebAuthnCredential{CredentialID: []byte("old"), Record: []byte("{}")}); err != nil {
		t.Fatal(err)
	}

	codes, err := newSetupCodes(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.setupCodes = codes
	issued, err := codes.Issue()
	if err != nil {
		t.Fatal(err)
	}
	code, err := os.ReadFile(issued.Path)
	if err != nil {
		t.Fatal(err)
	}

	body, _ := json.Marshal(setupcode.CompleteRequest{
		Username: "admin",
		Password: "quokka lantern orbit marmalade thistle",
		Code:     strings.TrimSpace(string(code)),
		Updates:  setupcode.UpdatesOn,
	})
	w := httptest.NewRecorder()
	s.handleSetupComplete(w, httptest.NewRequest(http.MethodPost, "/api/v1/setup/complete", bytes.NewReader(body)))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d (body %s)", w.Code, w.Body.String())
	}

	after, err := db.GetUser(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}
	if after.PasswordHash == admin.PasswordHash || after.TokenVersion <= admin.TokenVersion {
		t.Errorf("hash or token version unchanged: %+v", after)
	}
	if secret, enabled, _ := db.GetTOTP(ctx, "admin"); secret != "" || enabled {
		t.Errorf("TOTP survived setup: secret %q enabled %v", secret, enabled)
	}
	if creds, _ := db.ListWebAuthnCredentials(ctx, admin.ID); len(creds) != 0 {
		t.Errorf("passkeys survived setup: %d", len(creds))
	}
	if s.setupRequired() {
		t.Error("daemon still unclaimed after setup")
	}
}
