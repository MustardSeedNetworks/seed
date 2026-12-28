// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	// installedServiceEnv holds the setup-code path of an installed, unclaimed
	// Windows service. windows-service-check.ps1 sets it.
	installedServiceEnv = "SEED_TEST_INSTALLED_SERVICE_SETUP_CODE"

	// installedEditionEnv is the edition the installed service should run as.
	installedEditionEnv = "SEED_TEST_INSTALLED_SERVICE_EDITION"

	// installedIperf3Env is the file for the process number of the iperf3 server that
	// the installed service starts.
	installedIperf3Env = "SEED_TEST_INSTALLED_SERVICE_IPERF3"

	restartTestUser     = "restart-admin"
	restartTestPassword = "Restart-check-4384-passphrase"
	restartTestSecret   = "signing-secret-4384"
)

// TestStoredSecretSurvivesARestart saves a secret in a running daemon,
// restarts it and has it use the secret (#4384): the alert it sends must carry
// the signature only the saved secret produces.
func TestStoredSecretSurvivesARestart(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a real daemon; -short skips it")
	}
	if runtime.GOOS == "windows" {
		t.Skip("TestInstalledServiceKeepsSecrets covers the service there")
	}
	bin := buildSeedBinary(t)
	runDir := t.TempDir()
	writeQuietConfig(t, filepath.Join(runDir, "seed.json"), 19545)

	base, stop := startDaemon(t, bin, runDir)
	setupCode := filepath.Join(runDir, "state", "setup", "setup-code")
	requireSecretSurvives(t, base, setupCode, func() string {
		stop()
		base, _ = startDaemon(t, bin, runDir)
		return base
	})
}

// TestInstalledServiceKeepsSecrets is the same check on the installed Windows
// service, which has its own startup path.
func TestInstalledServiceKeepsSecrets(t *testing.T) {
	setupCode := os.Getenv(installedServiceEnv)
	if setupCode == "" {
		t.Skip("run by scripts/windows-service-check.ps1 -Stage secret")
	}
	const base = "https://localhost:8443"
	requireSecretSurvives(t, base, setupCode, func() string {
		out, err := exec.CommandContext(t.Context(), "powershell", "-NoProfile", "-Command",
			"Restart-Service SeedNetworkDiagnostics").CombinedOutput()
		require.NoError(t, err, string(out))
		return base
	})
}

// TestInstalledServiceEdition asks the installed Windows service which edition it
// runs as, with the account TestInstalledServiceKeepsSecrets set up. On Free it
// also has to say what is wrong with the saved license.
func TestInstalledServiceEdition(t *testing.T) {
	want := os.Getenv(installedEditionEnv)
	if want == "" {
		t.Skip("run by scripts/windows-service-check.ps1 -Stage license")
	}
	client := newDaemonClient(t, "https://localhost:8443")
	client.signIn()
	answer := client.send(http.MethodGet, "/license", nil)
	var got struct{ Tier, Reason string }
	require.NoError(t, json.Unmarshal(answer, &got))
	require.Equal(t, want, got.Tier, "%s", answer)
	require.Equal(t, want == "Free", got.Reason != "", "%s", answer)
}

// TestInstalledServiceStartsIperf3 has the installed Windows service start its iperf3
// server. The script then ends the service and looks for the process.
func TestInstalledServiceStartsIperf3(t *testing.T) {
	file := os.Getenv(installedIperf3Env)
	if file == "" {
		t.Skip("run by scripts/windows-service-check.ps1 -Stage iperf3")
	}
	client := newDaemonClient(t, "https://localhost:8443")
	client.signIn()
	answer := client.send(http.MethodPost, "/iperf/server", map[string]any{"action": "start", "port": 15201})
	var status struct{ PID int }
	require.NoError(t, json.Unmarshal(answer, &status))
	require.NotZero(t, status.PID, "%s", answer)
	require.NoError(t, os.WriteFile(file, []byte(strconv.Itoa(status.PID)), 0o600))
}

func requireSecretSurvives(t *testing.T, base, setupCodePath string, restart func() string) {
	t.Helper()
	var signedOK atomic.Bool
	receiver := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mac := hmac.New(sha256.New, []byte(restartTestSecret))
		_, _ = fmt.Fprintf(mac, "%s.%s", r.Header.Get("X-Seed-Timestamp"), body)
		signedOK.Store(r.Header.Get("X-Seed-Signature") == "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}))
	defer receiver.Close()

	code, err := os.ReadFile(setupCodePath)
	require.NoError(t, err)
	client := newDaemonClient(t, base)
	client.send(http.MethodPost, "/setup/complete", map[string]string{
		"code": strings.TrimSpace(string(code)), "username": restartTestUser,
		"password": restartTestPassword, "updates": "off",
	})
	client.signIn()
	client.send(http.MethodPut, "/settings", map[string]any{"alerts": map[string]any{
		"webhook": map[string]string{"url": receiver.URL, "secret": restartTestSecret},
	}})

	client = newDaemonClient(t, restart())
	client.signIn()
	client.send(http.MethodPost, "/settings/alerts/test", map[string]string{"channel": "webhook"})
	require.True(t, signedOK.Load(), "the alert after the restart is not signed with the saved secret")
}

// startDaemon runs seed serve in runDir and returns its address and a function
// that stops it.
func startDaemon(t *testing.T, bin, runDir string) (string, func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	cmd := daemonCommand(ctx, bin, runDir)
	logPath := filepath.Join(runDir, "daemon.log")
	daemonLog, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	require.NoError(t, err)
	cmd.Stdout, cmd.Stderr = daemonLog, daemonLog
	require.NoError(t, cmd.Start())
	exited := make(chan error, 1)
	ended := make(chan struct{})
	go func() {
		exited <- cmd.Wait()
		_ = daemonLog.Close()
		close(ended)
	}()
	// The daemon writes to runDir until it has ended, and runDir goes next.
	t.Cleanup(func() {
		cancel()
		<-ended
	})

	info := awaitPublishedPort(t, runDir, logPath, exited)
	return fmt.Sprintf("https://127.0.0.1:%d", info.Port), func() {
		require.NoError(t, cmd.Process.Signal(syscall.SIGTERM))
		select {
		case <-exited:
		case <-time.After(time.Minute):
			t.Fatalf("the daemon did not stop\n%s", readLog(logPath))
		}
	}
}

type daemonClient struct {
	t     *testing.T
	base  string
	http  *http.Client
	token string
	csrf  string
}

// newDaemonClient waits for the daemon at base to answer.
func newDaemonClient(t *testing.T, base string) *daemonClient {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	c := &daemonClient{t: t, base: base, http: &http.Client{
		Jar: jar, Timeout: 30 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
	}}
	require.Eventually(t, func() bool {
		resp, getErr := c.http.Get(base + "/__version")
		if getErr != nil {
			return false
		}
		_ = resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}, 90*time.Second, 500*time.Millisecond, "no answer from %s", base)
	return c
}

func (c *daemonClient) signIn() {
	c.t.Helper()
	var login tokenAnswer
	require.NoError(c.t, json.Unmarshal(c.send(http.MethodPost, "/auth/login",
		map[string]string{"username": restartTestUser, "password": restartTestPassword}), &login))
	c.token = login.Token
	var csrf tokenAnswer
	require.NoError(c.t, json.Unmarshal(c.send(http.MethodGet, "/auth/csrf", nil), &csrf))
	c.csrf = csrf.Token
}

// tokenAnswer is the token field the sign-in and CSRF answers share.
type tokenAnswer struct {
	Token string `json:"token"`
}

// send makes one API request and fails the test unless it succeeds.
func (c *daemonClient) send(method, path string, body any) []byte {
	c.t.Helper()
	payload, err := json.Marshal(body)
	require.NoError(c.t, err)
	req, err := http.NewRequestWithContext(c.t.Context(), method, c.base+"/api/v1"+path, bytes.NewReader(payload))
	require.NoError(c.t, err)
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	req.Header.Set("X-Csrf-Token", c.csrf)
	resp, err := c.http.Do(req)
	require.NoError(c.t, err)
	defer func() { _ = resp.Body.Close() }()
	answer, err := io.ReadAll(resp.Body)
	require.NoError(c.t, err)
	require.Less(c.t, resp.StatusCode, 300, "%s %s: %s", method, path, answer)
	return answer
}
