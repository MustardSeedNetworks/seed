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
	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
)

const setupTestPassword = "quokka lantern orbit marmalade thistle"

// claimableServer is an unclaimed daemon over a kept database that holds the
// previous owner's admin and a viewer named kris, with an outstanding setup
// code.
func claimableServer(t *testing.T) (*Server, *database.DB, string) {
	t.Helper()
	s, _, db := usersTestSetup(t)
	if _, err := db.CreateUser(t.Context(), "kris", "$2a$10$x", roles.Viewer); err != nil {
		t.Fatal(err)
	}
	cfg := config.DefaultConfig()
	cfg.Auth.DefaultPasswordHash = auth.SetupModePlaceholder
	s.config = cfg
	s.configPath = filepath.Join(t.TempDir(), "config.json")
	s.passkeyCeremonies = passkey.NewStore()
	s.passkeyGrants = recovery.NewGrants()
	s.updates = &updater{dir: t.TempDir()}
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
	return s, db, strings.TrimSpace(string(code))
}

func postSetup(t *testing.T, s *Server, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	s.handleSetupComplete(w, httptest.NewRequest(http.MethodPost, "/api/v1/setup/complete", bytes.NewReader(raw)))
	return w
}

// The operator names the admin at setup. The name is persisted in the config
// (recovery, `seed credentials` and the startup migration read it there),
// the user row is an active admin even when the name belonged to a viewer,
// and the running daemon signs the new name in.
func TestSetupClaimsTheChosenUsername(t *testing.T) {
	t.Parallel()
	for _, username := range []string{"netops", "kris", "x", "ops@example.com"} {
		t.Run(username, func(t *testing.T) {
			t.Parallel()
			s, db, code := claimableServer(t)
			w := postSetup(
				t,
				s,
				setupcode.CompleteRequest{
					Username: username,
					Password: setupTestPassword,
					Code:     code,
					Updates:  setupcode.UpdatesOn,
				},
			)
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d (body %s)", w.Code, w.Body.String())
			}
			assertClaimedAs(t, s, db, username)
		})
	}
}

// assertClaimedAs checks every place the claimed name must reach: the running
// config, the saved config, the user row and the daemon's sign-in.
func assertClaimedAs(t *testing.T, s *Server, db *database.DB, username string) {
	t.Helper()
	if got := s.config.Auth.DefaultUsername; got != username {
		t.Errorf("config username = %q, want %q", got, username)
	}
	saved, err := config.Load(s.configPath)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Auth.DefaultUsername != username || auth.IsDefaultPasswordHash(saved.Auth.DefaultPasswordHash) {
		t.Errorf("saved config names %q, claimed %v; want %q claimed",
			saved.Auth.DefaultUsername, !auth.IsDefaultPasswordHash(saved.Auth.DefaultPasswordHash), username)
	}
	row, err := db.GetUser(t.Context(), username)
	if err != nil {
		t.Fatal(err)
	}
	if row.Role != roles.Admin || !row.IsActive {
		t.Errorf("row = role %q active %v, want an active admin", row.Role, row.IsActive)
	}
	if err = s.authManager().VerifyPasswordOnly(t.Context(), username, setupTestPassword); err != nil {
		t.Errorf("daemon does not accept the chosen name: %v", err)
	}
}

// A refused username is a 400 that leaves the code valid and the daemon
// unclaimed, so the operator can correct it and resend.
func TestSetupRefusesAnInvalidUsername(t *testing.T) {
	t.Parallel()
	for name, username := range map[string]string{
		"missing":  "",
		"too long": strings.Repeat("a", 65),
		"space":    "net ops",
		"control":  "ad\x00min",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, _, code := claimableServer(t)
			w := postSetup(
				t,
				s,
				setupcode.CompleteRequest{
					Username: username,
					Password: setupTestPassword,
					Code:     code,
					Updates:  setupcode.UpdatesOn,
				},
			)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (body %s)", w.Code, w.Body.String())
			}
			if !s.setupRequired() {
				t.Fatal("daemon claimed with a refused username")
			}
			w = postSetup(
				t,
				s,
				setupcode.CompleteRequest{
					Username: "netops",
					Password: setupTestPassword,
					Code:     code,
					Updates:  setupcode.UpdatesOn,
				},
			)
			if w.Code != http.StatusOK {
				t.Fatalf("retry with the same code: status = %d (body %s)", w.Code, w.Body.String())
			}
		})
	}
}

// The setup code is checked before the name and the password, as in stem,
// niac and trellis: a caller without the code learns nothing about either
// rule, not even that a field is missing.
func TestSetupChecksTheCodeBeforeTheUsername(t *testing.T) {
	t.Parallel()
	for name, req := range map[string]setupcode.CompleteRequest{
		"refused name":           {Username: "net ops", Password: setupTestPassword, Code: "not-the-code", Updates: setupcode.UpdatesOn},
		"missing name, password": {Code: "not-the-code"},
		"missing everything":     {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s, _, _ := claimableServer(t)
			w := postSetup(t, s, req)
			if w.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403 for the wrong code (body %s)", w.Code, w.Body.String())
			}
		})
	}
}

// The wizard's update choice is saved before the claim opens the update
// gate: "on" is the default check mode and "off" is off.
func TestSetupSavesTheUpdateChoice(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name     string
		updates  setupcode.Updates
		wantMode update.Mode
	}{
		{name: "on", updates: setupcode.UpdatesOn, wantMode: update.ModeCheck},
		{name: "off", updates: setupcode.UpdatesOff, wantMode: update.ModeOff},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s, _, code := claimableServer(t)
			w := postSetup(t, s, setupcode.CompleteRequest{
				Username: "netops", Password: setupTestPassword, Code: code, Updates: tt.updates,
			})
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d (body %s)", w.Code, w.Body.String())
			}
			got, err := update.LoadSettings(s.updates.dir)
			if err != nil || got.Mode != tt.wantMode {
				t.Fatalf("saved %+v (%v), want mode %q", got, err, tt.wantMode)
			}
		})
	}
}

// A missing or unknown update choice is a 400 naming the field. It claims
// nothing, saves nothing and leaves the code valid for the retry.
func TestSetupRefusesAnInvalidUpdateChoice(t *testing.T) {
	t.Parallel()
	for _, updates := range []setupcode.Updates{"", "ON", "check"} {
		t.Run(string(updates), func(t *testing.T) {
			t.Parallel()
			s, _, code := claimableServer(t)
			w := postSetup(t, s, setupcode.CompleteRequest{
				Username: "netops", Password: setupTestPassword, Code: code, Updates: updates,
			})
			var body struct {
				Field string `json:"field"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &body); w.Code != http.StatusBadRequest ||
				err != nil || body.Field != "updates" {
				t.Fatalf("status = %d, body %s (%v); want 400 on field updates", w.Code, w.Body.String(), err)
			}
			if !s.setupRequired() {
				t.Fatal("a refused update choice claimed the install")
			}
			if _, err := os.Stat(filepath.Join(s.updates.dir, update.SettingsName)); !os.IsNotExist(err) {
				t.Fatalf("a refused update choice saved settings (%v)", err)
			}
			w = postSetup(t, s, setupcode.CompleteRequest{
				Username: "netops", Password: setupTestPassword, Code: code, Updates: setupcode.UpdatesOff,
			})
			if w.Code != http.StatusOK {
				t.Fatalf("retry with the same code: status = %d (body %s)", w.Code, w.Body.String())
			}
		})
	}
}
