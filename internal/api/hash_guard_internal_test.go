package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/passkey"
	"github.com/MustardSeedNetworks/roots/pkg/recovery"
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/config"
)

// occupyHashSlots holds every hashing slot one client may use until the
// returned release runs.
func occupyHashSlots(t *testing.T, s *Server, client string) func() {
	t.Helper()
	hold := make(chan struct{})
	var started, done sync.WaitGroup
	for range hashesPerClient {
		started.Add(1)
		done.Go(func() {
			_ = s.hashGuard.Hash(t.Context(), client, func() error {
				started.Done()
				<-hold
				return nil
			})
		})
	}
	started.Wait()
	return func() { close(hold); done.Wait() }
}

// Setup hashing runs under the login caps: with no slot free for the caller
// it answers 429 without hashing, and the code survives for a retry.
func TestSetupHashRunsUnderTheCaps(t *testing.T) {
	s, _, _ := usersTestSetup(t)
	cfg := config.DefaultConfig()
	cfg.Auth.DefaultUsername = "admin"
	cfg.Auth.DefaultPasswordHash = auth.SetupModePlaceholder
	s.config = cfg
	s.configPath = filepath.Join(t.TempDir(), "config.json")
	s.updates = &updater{dir: t.TempDir()}
	s.passkeyCeremonies = passkey.NewStore()
	s.passkeyGrants = recovery.NewGrants()
	codes, err := newSetupCodes(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.setupCodes = codes
	issued, err := codes.Issue()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(issued.Path)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(setupcode.CompleteRequest{
		Username: "admin",
		Password: "quokka lantern orbit marmalade thistle",
		Code:     strings.TrimSpace(string(raw)),
		Updates:  setupcode.UpdatesOn,
	})
	post := func() int {
		w := httptest.NewRecorder()
		s.handleSetupComplete(w, httptest.NewRequest(http.MethodPost, "/api/v1/setup/complete", bytes.NewReader(body)))
		return w.Code
	}

	release := occupyHashSlots(t, s, "192.0.2.1") // httptest's RemoteAddr
	if code := post(); code != http.StatusTooManyRequests {
		release()
		t.Fatalf("with no hashing slot: status = %d, want 429", code)
	}
	release()
	if code := post(); code != http.StatusOK {
		t.Fatalf("retry with the same code: status = %d, want 200", code)
	}
}

// Recovery hashing runs under the same caps, and a refused attempt keeps the
// token.
func TestRecoveryHashRunsUnderTheCaps(t *testing.T) {
	s, _, _ := usersTestSetup(t)
	cfg := config.DefaultConfig()
	cfg.Auth.DefaultUsername = "admin"
	cfg.Auth.DefaultPasswordHash = "$argon2id$claimed"
	s.config = cfg
	s.configPath = filepath.Join(t.TempDir(), "config.json")
	s.passkeyCeremonies = passkey.NewStore()
	s.passkeyGrants = recovery.NewGrants()
	s.loginLimiter = newLoginLimiter()
	dir := t.TempDir()
	var err error
	if s.recovery, err = newRecovery(dir); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, recoveryDirName, "recover"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	window, _ := pollRecovery(s.recovery)
	raw, err := os.ReadFile(window.Path)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(recovery.CompleteRequest{
		Token: strings.TrimSpace(string(raw)), Password: "quokka lantern orbit marmalade thistle",
	})
	post := func() int {
		w := httptest.NewRecorder()
		s.handleRecoveryComplete(
			w,
			httptest.NewRequest(http.MethodPost, "/api/v1/recovery/complete", bytes.NewReader(body)),
		)
		return w.Code
	}

	release := occupyHashSlots(t, s, "192.0.2.1")
	if code := post(); code != http.StatusTooManyRequests {
		release()
		t.Fatalf("with no hashing slot: status = %d, want 429", code)
	}
	release()
	if code := post(); code != http.StatusOK {
		t.Fatalf("retry with the same token: status = %d, want 200", code)
	}
}
