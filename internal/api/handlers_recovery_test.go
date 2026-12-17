package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/recovery"
	"github.com/MustardSeedNetworks/foundation/pkg/securedir"

	api "github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/testutil"
)

const recoveryPassword = "quokka lantern orbit marmalade thistle"

func postRecovery(t *testing.T, server *api.Server, token, password string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(map[string]string{"token": token, "password": password})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/recovery/complete", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	server.HandleRecoveryComplete(w, req)
	return w
}

func recoveryStatus(t *testing.T, server *api.Server) recovery.Status {
	t.Helper()
	w := httptest.NewRecorder()
	server.HandleRecoveryStatus(w, httptest.NewRequest(http.MethodGet, "/api/v1/recovery/status", http.NoBody))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	var resp recovery.Status
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp
}

func newRecoveryServer(t *testing.T) *api.Server {
	t.Helper()
	server := api.NewTestServer()
	server.SetConfigPath(filepath.Join(t.TempDir(), "config.json"))
	t.Cleanup(server.Close)
	return server
}

// canonicalDir resolves symlinks the way recovery does (macOS's /var is a
// link to /private/var), so a test can compare the paths status reports.
func canonicalDir(t *testing.T, dir string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func TestRecoveryUnavailableWithoutItsDirectory(t *testing.T) {
	server := newRecoveryServer(t)
	if recoveryStatus(t, server).Active {
		t.Error("status active with no recovery directory")
	}
	if w := postRecovery(t, server, "x", recoveryPassword); w.Code != http.StatusServiceUnavailable {
		t.Errorf("complete = %d, want 503", w.Code)
	}
}

// The trigger file opens a window; status reports it and names the token
// file without returning the token.
func TestRecoveryStatusFollowsTheTrigger(t *testing.T) {
	server := newRecoveryServer(t)
	dir := api.UseRecovery(t, server)
	if recoveryStatus(t, server).Active {
		t.Fatal("active before any trigger")
	}
	if err := os.WriteFile(filepath.Join(dir, "recover"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	server.HandleRecoveryStatus(w, httptest.NewRequest(http.MethodGet, "/api/v1/recovery/status", http.NoBody))
	var resp recovery.Status
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.Active || resp.ExpiresAt == nil || !resp.ExpiresAt.After(time.Now()) || resp.TokenStep == nil ||
		filepath.Dir(resp.TokenStep.File) != canonicalDir(t, dir) {
		t.Fatalf("status = %+v, want an active window naming a token in %s", resp, dir)
	}
	if _, err := os.Stat(filepath.Join(dir, "recover")); !os.IsNotExist(err) {
		t.Error("trigger file not consumed")
	}
	token, err := os.ReadFile(filepath.Join(dir, "recovery-token"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(w.Body.String(), strings.TrimSpace(string(token))) {
		t.Error("status returned the token")
	}
}

// The recovery page shows the trigger step whenever recovery is available and
// the token step only while a token is outstanding, each the exact foundation
// command for its file.
func TestRecoveryStatusHostSteps(t *testing.T) {
	none := func(string) *securedir.HostStep { return nil }
	trigger := func(dir string) *securedir.HostStep {
		step := securedir.CreateStep(filepath.Join(dir, "recover"))
		return &step
	}
	token := func(dir string) *securedir.HostStep {
		step := securedir.ReadStep(filepath.Join(dir, "recovery-token"))
		return &step
	}
	tests := []struct {
		name        string
		useRecovery bool
		requested   bool
		wantTrigger func(dir string) *securedir.HostStep
		wantToken   func(dir string) *securedir.HostStep
	}{
		{"recovery unavailable", false, false, none, none},
		{"no token requested", true, false, trigger, none},
		{"token outstanding", true, true, trigger, token},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newRecoveryServer(t)
			var dir string
			if tt.useRecovery {
				dir = canonicalDir(t, api.UseRecovery(t, server))
			}
			if tt.requested {
				if err := os.WriteFile(filepath.Join(dir, "recover"), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			resp := recoveryStatus(t, server)
			if resp.Active != tt.requested {
				t.Errorf("active = %v, want %v", resp.Active, tt.requested)
			}
			if got, want := resp.TriggerStep, tt.wantTrigger(dir); !reflect.DeepEqual(got, want) {
				t.Errorf("triggerStep = %+v, want %+v", got, want)
			}
			if got, want := resp.TokenStep, tt.wantToken(dir); !reflect.DeepEqual(got, want) {
				t.Errorf("tokenStep = %+v, want %+v", got, want)
			}
		})
	}
}

// The token is checked before the password: without it a weak password is
// 401, not 400, so it never reaches the policy or the hash. A rejected
// password keeps the token; a successful reset spends it.
func TestRecoveryTokenIsCheckedFirstAndWorksOnce(t *testing.T) {
	server := newRecoveryServer(t)
	token := api.RequestRecoveryToken(t, server)

	steps := []struct {
		name     string
		token    string
		password string
		want     int
	}{
		{"wrong token, weak password", "WRONG-WRONG-WRONG-WRONG", "password", http.StatusUnauthorized},
		{"wrong token, strong password", "WRONG-WRONG-WRONG-WRONG", recoveryPassword, http.StatusUnauthorized},
		{"right token, weak password", token, "Password1234!", http.StatusBadRequest},
		{"right token, strong password", strings.ToLower(token), recoveryPassword, http.StatusOK},
		{"spent token", token, recoveryPassword, http.StatusUnauthorized},
	}
	for _, step := range steps {
		if w := postRecovery(t, server, step.token, step.password); w.Code != step.want {
			t.Fatalf("%s: status = %d, want %d (body %s)", step.name, w.Code, step.want, w.Body.String())
		}
	}
	if recoveryStatus(t, server).Active {
		t.Error("window still open after a completed recovery")
	}
}

func TestHandleRecoveryCompleteInvalidJSON(t *testing.T) {
	server := newRecoveryServer(t)
	api.UseRecovery(t, server)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/recovery/complete", strings.NewReader("{not json"))
	w := httptest.NewRecorder()
	server.HandleRecoveryComplete(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
}

// An install not yet set up has nothing to recover: its status is exactly
// {"active":false} and a trigger file is left alone rather than turned into a
// token.
func TestRecoveryStatusBeforeSetup(t *testing.T) {
	server := api.NewTestServerWithConfig(testutil.NewConfigBuilder().
		WithAuth(testutil.GetTestDefaults().Auth.Username, auth.SetupModePlaceholder).
		Build())
	server.SetConfigPath(filepath.Join(t.TempDir(), "config.json"))
	t.Cleanup(server.Close)
	dir := api.UseRecovery(t, server)
	trigger := filepath.Join(dir, "recover")
	if err := os.WriteFile(trigger, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	w := httptest.NewRecorder()
	server.HandleRecoveryStatus(w, httptest.NewRequest(http.MethodGet, "/api/v1/recovery/status", http.NoBody))

	if got := strings.TrimSpace(w.Body.String()); got != `{"active":false}` {
		t.Errorf("status = %s, want only {\"active\":false}", got)
	}
	if _, err := os.Stat(trigger); err != nil {
		t.Errorf("trigger consumed before setup: %v", err)
	}
}
