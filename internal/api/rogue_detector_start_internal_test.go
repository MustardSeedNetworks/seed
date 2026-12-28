package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/capture"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/dhcp"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
)

// rogueServer is a real server whose rogue DHCP detector watches rogue0 over a
// fake capture. No interface is selected, so nothing else captures.
func rogueServer(t *testing.T, enabled bool, approved ...string) *Server {
	t.Helper()
	cfg := config.DefaultConfig()
	cfg.Server.Port = 0
	cfg.Database.Path = filepath.Join(t.TempDir(), "seed.db")
	cfg.NetworkDiscovery.Enabled = false
	cfg.DHCP.RogueDetection.Enabled = enabled
	s := MustNewServer(t, Deps{
		Config: cfg, ConfigPath: filepath.Join(t.TempDir(), "seed.json"), CertDir: t.TempDir(),
	})
	t.Cleanup(s.Close)
	ApproveInterfacesForTest(t, s, approved...)
	s.rogueDet = dhcp.NewRogueDetector(&dhcp.RogueDetectorConfig{Interface: "rogue0"}, dhcp.WithCapture(&quietOpener{}))
	return s
}

// The detector follows its configuration from server start, with nobody
// touching the API, and stops with the server.
func TestServerStartStartsTheRogueDetector(t *testing.T) {
	tests := []struct {
		name     string
		enabled  bool
		approved []string
		want     bool
	}{
		{"turned on", true, []string{"rogue0"}, true},
		{"turned off", false, []string{"rogue0"}, false},
		{"turned on, interface not approved", true, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := rogueServer(t, tt.enabled, tt.approved...)
			working := &startedEngine{started: make(chan struct{})}
			require.NoError(t, s.engines.Register(working))
			served := make(chan error, 1)
			go func() { served <- s.Start() }()
			select {
			case <-working.started: // the engines come after the detector
			case <-time.After(30 * time.Second):
				t.Fatal("the server did not start its work")
			}
			require.Equal(t, tt.want, s.rogueDetector().IsRunning())

			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			require.NoError(t, s.Shutdown(ctx))
			require.NoError(t, <-served)
			require.False(t, s.rogueDetector().IsRunning())
		})
	}
}

// startedEngine says when it is started, and then waits for proceed if there is one.
type startedEngine struct {
	started chan struct{}
	proceed chan struct{}
	stopped atomic.Bool
}

func (e *startedEngine) Name() string { return "started" }

func (e *startedEngine) Start(context.Context) error {
	close(e.started)
	if e.proceed != nil {
		<-e.proceed
	}
	return nil
}

func (e *startedEngine) Stop(context.Context) error {
	e.stopped.Store(true)
	return nil
}

// An updater may stop a new release right after it has begun to serve.
func TestNoWorkStartsAfterShutdown(t *testing.T) {
	s := rogueServer(t, true, "rogue0")
	working := &startedEngine{started: make(chan struct{})}
	require.NoError(t, s.engines.Register(working))

	require.NoError(t, s.Shutdown(t.Context()))
	s.startWork()

	require.False(t, s.rogueDetector().IsRunning())
	select {
	case <-working.started:
		t.Error("the engines were started after the shutdown")
	default:
	}
}

func TestShutdownStopsWorkThatWasStillStarting(t *testing.T) {
	s := rogueServer(t, true, "rogue0")
	working := &startedEngine{started: make(chan struct{}), proceed: make(chan struct{})}
	require.NoError(t, s.engines.Register(working))

	begun := make(chan struct{})
	go func() {
		defer close(begun)
		s.startWork()
	}()
	<-working.started
	time.AfterFunc(200*time.Millisecond, func() { close(working.proceed) })

	require.NoError(t, s.Shutdown(t.Context()))
	<-begun
	require.True(t, working.stopped.Load(), "the engines were started after the shutdown had passed them")
	require.False(t, s.rogueDetector().IsRunning())
}

// Choosing an approved interface moves the detector there and starts it;
// choosing an unapproved one ends it: it watches neither.
func TestRogueDetectorFollowsTheSelectedInterface(t *testing.T) {
	s := rogueServer(t, true, "rogue1")
	s.syncRogueDetector()
	require.False(t, s.rogueDetector().IsRunning(), "started on an unapproved interface")

	s.moveRogueDetector("rogue1")
	require.True(t, s.rogueDetector().IsRunning())
	s.moveRogueDetector("rogue2")
	require.False(t, s.rogueDetector().IsRunning())
	require.Equal(t, "rogue2", s.rogueDetector().GetConfig().Interface)
	s.moveRogueDetector("rogue1")
	require.True(t, s.rogueDetector().IsRunning())

	s.config.DHCP.RogueDetection.Enabled = false
	s.syncRogueDetector()
	require.False(t, s.rogueDetector().IsRunning())
}

// Starting and stopping the detector takes the role that its settings take;
// anyone signed in reads whether it runs.
func TestStartingAndStoppingTheRogueDetectorTakesAnOperator(t *testing.T) {
	s, db := routedServer(t, "viewer1", roles.Viewer)
	seedRoledUser(t, db, "operator1", roles.Operator)
	s.config.DHCP.RogueDetection.Enabled = true
	s.rogueDet = dhcp.NewRogueDetector(&dhcp.RogueDetectorConfig{Interface: "rogue0"}, dhcp.WithCapture(&quietOpener{}))
	ApproveInterfacesForTest(t, s, "rogue0")
	for _, step := range []struct {
		user, method, body string
		status             int
		running            bool
	}{
		{"viewer1", http.MethodPost, `{"action":"start"}`, http.StatusForbidden, false},
		{"operator1", http.MethodPost, `{"action":"start"}`, http.StatusOK, true},
		{"viewer1", http.MethodPost, `{"action":"stop"}`, http.StatusForbidden, true},
		{"viewer1", http.MethodGet, "", http.StatusOK, true},
		{"operator1", http.MethodPost, `{"action":"stop"}`, http.StatusOK, false},
	} {
		access := s.TestAccessToken(t, step.user)
		req := httptest.NewRequest(step.method, APIVersionPrefix+"/telemetry/dhcp/rogue", strings.NewReader(step.body))
		req.Header.Set("Authorization", "Bearer "+access)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Csrf-Token", s.TestCSRFToken(t, access))
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		require.Equal(t, step.status, w.Code, "%s %s as %s: %s", step.method, step.body, step.user, w.Body)
		require.Equal(t, step.running, s.rogueDetector().IsRunning(), "after %s as %s", step.body, step.user)
	}
}

// failingOpener is a capture that the system refuses.
type failingOpener struct{ err error }

func (o failingOpener) OpenLive(string, int32, bool, time.Duration) (capture.Handle, error) {
	return nil, o.err
}

// Turned on but not running, the status says why and what to do.
func TestRogueDetectorStatusSaysWhyItDoesNotRun(t *testing.T) {
	tests := []struct {
		name     string
		enabled  bool
		approved []string
		opener   capture.Opener
		running  bool
		why      string
	}{
		{"off", false, []string{"rogue0"}, &quietOpener{}, false, ""},
		{"runs", true, []string{"rogue0"}, &quietOpener{}, true, ""},
		{"not approved", true, nil, &quietOpener{}, false, "interface"},
		{"no privilege", true, []string{"rogue0"}, failingOpener{syscall.EPERM}, false, "privilege"},
		{"another failure", true, []string{"rogue0"}, failingOpener{errors.New("no")}, false, "does not run"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := rogueServer(t, tt.enabled, tt.approved...)
			s.rogueDet = dhcp.NewRogueDetector(
				&dhcp.RogueDetectorConfig{Interface: "rogue0"}, dhcp.WithCapture(tt.opener))
			s.syncRogueDetector()
			t.Cleanup(func() { _ = s.rogueDet.Stop() })

			w := httptest.NewRecorder()
			s.handleRogueDHCP(w, httptest.NewRequest(http.MethodGet, "/", http.NoBody))
			var got RogueDHCPResponse
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
			require.Equal(t, tt.enabled, got.Enabled)
			require.Equal(t, tt.running, got.Running)
			require.Contains(t, got.Error, tt.why)
			require.Equal(t, tt.why == "", got.Error == "" && got.Hint == "", "%+v", got)
		})
	}
}

func TestKnownDHCPServersAreChecked(t *testing.T) {
	s := rogueServer(t, false)
	put := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.handleRogueDHCPConfig(w, httptest.NewRequest(http.MethodPut, "/", strings.NewReader(body)))
		return w
	}
	require.Equal(t, http.StatusOK, put(`{"knownServers":[{"address":"192.0.2.1",`+
		`"hardwareAddresses":["02-00-00-00-00-AB","02:00:00:00:00:ab"]}]}`).Code)
	macs := func(n int) string {
		list := make([]string, n)
		for i := range list {
			list[i] = fmt.Sprintf(`"02:00:00:00:00:%02x"`, i)
		}
		return strings.Join(list, ",")
	}
	for name, server := range map[string]string{
		"empty":            `{"address":""}`,
		"name":             `{"address":"router"}`,
		"short":            `{"address":"192.0.2"}`,
		"IPv6":             `{"address":"2001:db8::1"}`,
		"twice":            `{"address":"192.0.2.2"}`,
		"no hardware":      `{"address":"192.0.2.3","hardwareAddresses":["router"]}`,
		"longer hardware":  `{"address":"192.0.2.3","hardwareAddresses":["02:00:00:00:00:00:00:01"]}`,
		"too many devices": `{"address":"192.0.2.3","hardwareAddresses":[` + macs(dhcp.MaxServerDevices+1) + `]}`,
	} {
		w := put(`{"enabled":true,"knownServers":[{"address":"192.0.2.2"},` + server + `]}`)
		require.Equal(t, http.StatusBadRequest, w.Code, "%s: %s", name, w.Body)
		require.Contains(t, w.Body.String(), "number 2", name)
	}
	require.Equal(t, []config.KnownDHCPServer{
		{Address: "192.0.2.1", HardwareAddresses: []string{"02:00:00:00:00:ab"}},
	}, s.config.DHCP.RogueDetection.KnownServers)
	require.False(t, s.config.DHCP.RogueDetection.Enabled)
	require.Equal(t, http.StatusOK, put(`{"knownServers":[]}`).Code)
	require.Empty(t, s.rogueDetector().GetConfig().KnownServers)
}
