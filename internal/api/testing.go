package api

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/stepup"
	"github.com/MustardSeedNetworks/roots/pkg/totp"

	"github.com/MustardSeedNetworks/roots/pkg/csrf"
	"github.com/MustardSeedNetworks/roots/pkg/fleet"
	"github.com/MustardSeedNetworks/roots/pkg/passkey"
	"github.com/MustardSeedNetworks/roots/pkg/recovery"

	alertdelivery "github.com/MustardSeedNetworks/seed/internal/alerts/delivery"
	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/dhcp"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/cable"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/dns"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/gateway"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/iperf"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/speedtest"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/vlan"
	"github.com/MustardSeedNetworks/seed/internal/engine"
	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
	"github.com/MustardSeedNetworks/seed/internal/netif"
	"github.com/MustardSeedNetworks/seed/internal/pipeline/publicip"
	"github.com/MustardSeedNetworks/seed/internal/testutil"
	"github.com/MustardSeedNetworks/seed/internal/wifi"
)

// errIperfNotInTestServer is what the test server's iperf3 version probe
// answers: it has no binary to probe, and execing one is what #2530 removes.
var errIperfNotInTestServer = errors.New("iperf3 is not probed by the test server")

// NewTestServer creates a minimal server instance for testing.
// This is used by integration tests to verify auth and routing behavior.
// IMPORTANT: Call defer server.Close() after creating the server to avoid goroutine leaks.
func NewTestServer() *Server {
	// Use testutil for consistent test configuration
	testConfig := testutil.NewConfigBuilder().Build()

	return NewTestServerWithConfig(testConfig)
}

// Close cleans up test server resources to prevent goroutine leaks.
// This should be called with defer after creating a test server.
func (s *Server) Close() {
	// Stop CSRF manager
	if s.csrf != nil {
		s.csrf.Stop()
	}

	// Stop link monitor
	if s.linkMon != nil {
		s.linkMon.Stop()
	}

	// Stop discovery service
	if s.discoverySvc != nil {
		s.discoverySvc.Stop()
	}

	// Stop discovery engine (fixes EventBus goroutine leak)
	if s.discoveryEng != nil {
		s.discoveryEng.Stop()
	}

	// Stop SSE hub
	if s.sse != nil {
		s.sse.Shutdown()
	}

	// The gateway tester opened an ICMP socket at construction (#2719).
	if s.gatewayTest != nil {
		s.gatewayTest.Close()
	}
}

// testEpoch is a test server's session epoch: the user store's once a test
// wires one, otherwise 1 for any named account, so a test that never stands up
// a database can still open a session.
func (s *Server) testEpoch(account string) uint64 {
	if s.authMgr.HasUserStore() || account == "" {
		return s.authMgr.Epoch(account)
	}
	return 1
}

// testSessionClient is a test server's session client, gated like testEpoch:
// the database's answer once a test wires a user store, otherwise the default
// client.
func (s *Server) testSessionClient(ctx context.Context, username string) (string, error) {
	if s.authMgr.HasUserStore() {
		return s.resolveClientID(ctx, username)
	}
	return auth.DefaultClientID, nil
}

// SetTestPersistence attaches a store to the test server, so tests of the
// persistence-backed endpoints need not stand up the full NewServer
// dependency graph.
func SetTestPersistence(s *Server, persist *app.Persistence) {
	s.persist = persist
	if persist != nil {
		persist.OnSessionsEnded(s.accountSessionsEnded)
	}
}

// ResetMFAAttempts clears the package-level MFA rate-limit store.
// Tests call this in t.Cleanup or at the start of each case to avoid
// cross-test bleed-through (the store is process-global).
func ResetMFAAttempts() {
	mfaAttempts.Reset()
}

// noApprovalsForTest is an approvals file that does not exist, so it
// approves nothing; a test that runs a gated action approves its interface
// with ApproveInterfacesForTest.
func noApprovalsForTest() ifapproval.Store {
	return ifapproval.Own(filepath.Join(os.TempDir(), "seed-test-server-approves-nothing", ifapproval.FileName))
}

// adapterNames are a computer's adapters by GUID, as on Windows; without any,
// names are what stays.
type adapterNames map[string]string

func (a adapterNames) Identify(name string) (string, error) {
	if len(a) == 0 {
		return "", nil
	}
	guid := ""
	for g, n := range a {
		if n != name {
			continue
		}
		if guid != "" {
			return "", ifapproval.ErrSameName
		}
		guid = g
	}
	if guid == "" {
		return "", ifapproval.ErrNoAdapter
	}
	return guid, nil
}

func (a adapterNames) NameNow(name, guid string) (string, error) {
	if guid == "" {
		return name, nil
	}
	if now, ok := a[guid]; ok {
		return now, nil
	}
	return "", ifapproval.ErrNoAdapter
}

// IsApproved knows of no approval; a test that needs one has an [ifapproval.Store].
func (adapterNames) IsApproved(string) (bool, error) { return false, nil }

// NewTestServerWithConfig creates a test server with a specific config.
// This allows tests to customize the server configuration.
// Uses a mock network manager to avoid slow hardware detection while still
// allowing handlers to work properly with realistic interface data.
func NewTestServerWithConfig(cfg *config.Config) *Server {
	// Use mock network manager to avoid slow hardware detection.
	// The mock provides realistic interface data for handler testing.
	netMgr := netif.NewMockManager(netif.DefaultMockConfig())

	// Create server with the lightweight subset of services tests need (D1).
	s := &Server{
		config:        cfg,
		configPath:    filepath.Join(os.TempDir(), "test-config.yaml"),
		logPath:       filepath.Join(os.TempDir(), "test.log"),
		certDir:       selfSignedCertDir,
		icmpAvailable: true,
		engines:       engine.NewRegistry(nil),

		passkeyCeremonies: passkey.NewStore(),
		passkeyGrants:     recovery.NewGrants(),
		totpEnrolments:    newTOTPEnrolments(nil),
	}

	s.interfaces = noApprovalsForTest()
	s.choice.names = adapterNames{}

	// Initialize services
	s.netMgr = netMgr
	s.linkMon = netif.NewLinkMonitor(s.currentInterface())

	s.authMgr = auth.NewManager(cfg.Auth.DefaultUsername, cfg.Auth.DefaultPasswordHash)
	s.csrf = csrf.NewManager()
	sessions, err := newSessions(s.testEpoch, s.csrf)
	if err != nil {
		panic(err)
	}
	s.sessions = sessions
	if s.transport, err = newTransport(cfg.Security.AllowedOrigins); err != nil {
		panic(err)
	}
	s.sessionClient = s.testSessionClient
	s.totpCodes = totp.NewVerifier(nil)
	s.hashGuard = newHashGuard()
	s.stepUps = stepup.New(nil, nil)
	s.startedAt = time.Now()
	if s.fleet, err = fleet.NewDirectory(fleet.Seed); err != nil {
		panic(err)
	}
	s.restart = make(chan struct{}, 1)
	// setupCodes stays nil: a test that exercises setup calls UseSetupCodes
	// or IssueSetupToken, which point it at the test's own directory.

	s.loginLimiter = newLoginLimiter()
	s.endpointLimiter = newEndpointLimiter()
	s.ssoLimiter = newSSOLimiter()
	s.stepUpSSOLimiter = newStepUpSSOLimiter()

	// Skip slow discovery initialization (OUI database loading, EventBus goroutines).
	// deviceDisc, discoverySvc, discoveryEng are nil by default; handlers check for
	// nil and return appropriate errors.

	// Initialize lightweight telemetry services (no slow I/O)
	s.dnsTest = dns.NewTesterForInterface("", cfg.DNS.TestHostname, dns.DefaultThresholds(), s.currentInterface())
	s.dhcpMon = dhcp.NewMonitor(s.currentInterface())
	s.gatewayTest = gateway.NewTester(gateway.DefaultThresholds())
	s.vlanMgr = vlan.NewManager(s.currentInterface())
	s.speedtestTest = speedtest.NewTesterWithConfig(cfg.Speedtest.ServerID)
	s.iperf = iperfDeps{
		mgr:     iperf.NewManager(),
		version: func() (string, error) { return "", errIperfNotInTestServer },
	}
	s.cableTest = cable.NewTester(s.currentInterface())
	s.publicIP = publicip.NewChecker()

	s.wifiMgr = wifi.NewManager(s.currentInterface())

	// Initialize SSE hub
	s.sse = NewSSEHub()

	// Wire the ADR-0020 use-cases the same way NewServer does, so handlers that
	// depend on them work under the test harness. The Wi-Fi use-cases degrade
	// gracefully here: no visibility component, scanner, or discovery bridge is
	// wired, so reads return empty results and management/discovery report the
	// adapter-absent states.
	s.settingsStore = app.NewSettings(s.persistence, s.config)
	s.settingsManagement = app.NewSettingsManagement(s.config, s.configPath,
		func() *alertdelivery.Manager { return s.alertDelivery })
	s.securitySettings = app.NewSecuritySettings(s.config, s.configPath, s.rogueDetector)
	s.healthSettings = app.NewHealthSettings(
		s.persistence, s.rescheduleProbeEngine,
		s.config, s.configPath, s.dnsTester, s.speedtestTester,
	)
	s.profiles = app.NewProfiles(s.persistence, s.config, s.configPath)
	s.networkIP = app.NewNetworkIP(s.netManager)
	s.alertRules = app.NewAlertRules(s.persistence)
	s.initUseCases()

	// Setup routes
	s.setupRoutes()

	return s
}
