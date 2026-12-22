package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"

	"github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/testutil"
)

// strongSetupPassword passes the policy.
const strongSetupPassword = "quokka lantern orbit marmalade thistle"

func newSetupPendingServer(t *testing.T) *api.Server {
	t.Helper()
	cfg := testutil.NewConfigBuilder().
		WithAuth(testutil.GetTestDefaults().Auth.Username, auth.SetupModePlaceholder).
		Build()
	server := api.NewTestServerWithConfig(cfg)
	server.SetConfigPath(filepath.Join(t.TempDir(), "config.yaml"))
	server.SetUpdateDir(t.TempDir())
	t.Cleanup(server.Close)
	return server
}

func postSetupComplete(t *testing.T, server *api.Server, password, token string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(
		setupcode.CompleteRequest{Username: "admin", Password: password, Code: token, Updates: setupcode.UpdatesOn},
	)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/setup/complete", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	server.HandleSetupComplete(w, req)
	return w
}

// Setup status answers any network peer, so it must name the token's file
// and never hand out the token itself: whoever holds the token sets the admin
// password.
func TestSetupStatusNeverReturnsTheToken(t *testing.T) {
	server := newSetupPendingServer(t)
	token := api.IssueSetupToken(t, server)

	w := httptest.NewRecorder()
	server.HandleSetupStatus(w, httptest.NewRequest(http.MethodGet, "/api/v1/setup/status", http.NoBody))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), token) {
		t.Fatalf("setup status returned the setup token: %s", w.Body.String())
	}
	var resp setupcode.Status
	dec := json.NewDecoder(w.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !resp.NeedsSetup || resp.SetupCodeStep == nil || resp.ExpiresAt == nil ||
		resp.DefaultUsername != setupcode.DefaultUsername {
		t.Errorf("response = %+v, want needsSetup, the default name, the step that reads the code and its expiry",
			resp)
	}
}

// The setup page shows the host step only while there is a code to read, and
// the step is roots' exact read command for the file the daemon wrote.
func TestSetupStatusCodeStep(t *testing.T) {
	tests := []struct {
		name     string
		server   func(t *testing.T) *api.Server
		wantStep bool
	}{
		{"pending with a code", func(t *testing.T) *api.Server {
			server := newSetupPendingServer(t)
			api.UseSetupCodes(t, server)
			return server
		}, true},
		{"already set up", func(t *testing.T) *api.Server {
			server := api.NewTestServer()
			t.Cleanup(server.Close)
			return server
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			step := setupStatus(t, tt.server(t)).SetupCodeStep
			if !tt.wantStep {
				if step != nil {
					t.Fatalf("setupCodeStep = %+v, want none", step)
				}
				return
			}
			if step == nil || filepath.Base(step.File) != "setup-code" {
				t.Fatalf("setupCodeStep = %+v, want the setup-code file", step)
			}
			if want := securedir.ReadStep(step.File); *step != want {
				t.Errorf("setupCodeStep = %+v, want %+v", *step, want)
			}
		})
	}
}

func TestSetupCompleteRequiresTheFileToken(t *testing.T) {
	password := strongSetupPassword
	tests := []struct {
		name  string
		issue bool
		token func(issued string) string
		want  int
	}{
		{"no code issued", false, func(string) string { return "anything" }, http.StatusForbidden},
		{"wrong token", true, func(string) string { return "not-the-token" }, http.StatusForbidden},
		{"token from the file", true, func(issued string) string { return issued }, http.StatusOK},
		{"token pasted with its newline", true, func(issued string) string { return issued + "\n" }, http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := newSetupPendingServer(t)
			issued := ""
			if tt.issue {
				issued = api.IssueSetupToken(t, server)
			} else {
				api.UseSetupCodes(t, server)
			}
			w := postSetupComplete(t, server, password, tt.token(issued))
			if w.Code != tt.want {
				t.Fatalf("status = %d, want %d (body %s)", w.Code, tt.want, w.Body.String())
			}
			if tt.want != http.StatusForbidden {
				return
			}
			// The field sends the wizard back to the step that takes the code.
			var body apierr.Body
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Field != "code" {
				t.Fatalf("refusal body %s (%v), want field \"code\"", w.Body.String(), err)
			}
		})
	}
}

// A password the policy rejects must not cost the operator the token, and a
// completed setup must remove the token's file.
func TestSetupTokenOutlivesAPolicyRejection(t *testing.T) {
	server := newSetupPendingServer(t)
	token := api.IssueSetupToken(t, server)

	if w := postSetupComplete(t, server, "password", token); w.Code != http.StatusBadRequest {
		t.Fatalf("weak password: status = %d, want 400 (body %s)", w.Code, w.Body.String())
	}
	if w := postSetupComplete(t, server, strongSetupPassword, token); w.Code != http.StatusOK {
		t.Fatalf("retry with the same token: status = %d, want 200 (body %s)", w.Code, w.Body.String())
	}

	w := httptest.NewRecorder()
	server.HandleSetupStatus(w, httptest.NewRequest(http.MethodGet, "/api/v1/setup/status", http.NoBody))
	var resp setupcode.Status
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.NeedsSetup {
		t.Fatal("setup still pending after a successful completion")
	}
}

// setupStatus returns the decoded setup status.
func setupStatus(t *testing.T, server *api.Server) setupcode.Status {
	t.Helper()
	w := httptest.NewRecorder()
	server.HandleSetupStatus(w, httptest.NewRequest(http.MethodGet, "/api/v1/setup/status", http.NoBody))
	var resp setupcode.Status
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return resp
}

// setupCodeFile is the file setup status tells the operator to read.
func setupCodeFile(t *testing.T, server *api.Server) string {
	t.Helper()
	step := setupStatus(t, server).SetupCodeStep
	if step == nil {
		t.Fatal("setup status carried no setup-code step")
	}
	return step.File
}

// The code file is owner-only in an owner-only directory of its own, and a
// completed setup removes it.
func TestSetupCodeFileIsOwnerOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no POSIX mode bits; securedir checks the ACL instead")
	}
	server := newSetupPendingServer(t)
	code := api.IssueSetupToken(t, server)
	path := setupCodeFile(t, server)

	for p, want := range map[string]os.FileMode{path: 0o600, filepath.Dir(path): 0o700} {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if mode := info.Mode().Perm(); mode != want {
			t.Errorf("%s mode = %o, want %o", p, mode, want)
		}
	}

	if w := postSetupComplete(t, server, strongSetupPassword, code); w.Code != http.StatusOK {
		t.Fatalf("complete: status = %d (body %s)", w.Code, w.Body.String())
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("code file still present after setup: %v", err)
	}
	if w := postSetupComplete(t, server, strongSetupPassword, code); w.Code != http.StatusConflict {
		t.Errorf("reused code: status = %d, want 409 (setup already completed)", w.Code)
	}
}

// The code is checked before the password: a caller without it gets 403 for
// a weak password too, so it never reaches the policy or the Argon2 hash.
func TestSetupCodeIsCheckedBeforeThePassword(t *testing.T) {
	server := newSetupPendingServer(t)
	api.IssueSetupToken(t, server)
	for _, password := range []string{"password", strongSetupPassword} {
		if w := postSetupComplete(t, server, password, "WRONG-WRONG-WRONG-WRONG"); w.Code != http.StatusForbidden {
			t.Errorf("password %q with a wrong code: status = %d, want 403 (body %s)",
				password, w.Code, w.Body.String())
		}
	}
}

// Setup status reissues a code when none is outstanding, so a daemon whose
// code was used up or expired never needs a restart to be claimed.
func TestSetupStatusIssuesACodeWhenNoneIsOutstanding(t *testing.T) {
	server := newSetupPendingServer(t)
	api.UseSetupCodes(t, server)
	path := setupCodeFile(t, server)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if w := postSetupComplete(t, server, strongSetupPassword, strings.ToLower(string(raw))); w.Code != http.StatusOK {
		t.Fatalf("code as copied (lower case, newline): status = %d (body %s)", w.Code, w.Body.String())
	}
}

// Two requests racing with the same code: exactly one claims.
func TestSetupCodeClaimsOnce(t *testing.T) {
	server := newSetupPendingServer(t)
	code := api.IssueSetupToken(t, server)
	codes := make(chan int, 2)
	for range 2 {
		go func() { codes <- postSetupComplete(t, server, strongSetupPassword, code).Code }()
	}
	got := []int{<-codes, <-codes}
	ok := 0
	for _, c := range got {
		if c == http.StatusOK {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("statuses = %v, want exactly one 200", got)
	}
}

// A pending install that cannot write its setup code answers setup/status with
// the fleet's 503, naming the log and the headless claim, rather than a status
// with no step to follow. Once the directory is repaired the next request
// issues a code, with no restart (FR-F6).
func TestSetupStatusRecoversOnceTheDirectoryIsRepaired(t *testing.T) {
	server := newSetupPendingServer(t)
	broken := api.BreakSetupCodes(t, server)
	status := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		server.HandleSetupStatus(w, httptest.NewRequest(http.MethodGet, "/api/v1/setup/status", http.NoBody))
		return w
	}

	w := status()
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503 (body %s)", w.Code, w.Body.String())
	}
	for _, want := range []string{`"code":"unavailable"`, "`seed setup --generate-password`"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Fatalf("body = %s, want %s", w.Body.String(), want)
		}
	}

	if err := os.Remove(broken); err != nil {
		t.Fatal(err)
	}
	if w = status(); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"needsSetup":true`) {
		t.Fatalf("status after the repair = %d %s, want a code to read", w.Code, w.Body.String())
	}
}
