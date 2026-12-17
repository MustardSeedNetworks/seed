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

	"github.com/MustardSeedNetworks/foundation/pkg/passkey"
	"github.com/MustardSeedNetworks/foundation/pkg/setupcode"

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
				setupcode.CompleteRequest{Username: username, Password: setupTestPassword, Code: code},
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
				setupcode.CompleteRequest{Username: username, Password: setupTestPassword, Code: code},
			)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (body %s)", w.Code, w.Body.String())
			}
			if !s.setupRequired() {
				t.Fatal("daemon claimed with a refused username")
			}
			w = postSetup(t, s, setupcode.CompleteRequest{Username: "netops", Password: setupTestPassword, Code: code})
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
		"refused name":           {Username: "net ops", Password: setupTestPassword, Code: "not-the-code"},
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
