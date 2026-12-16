package api

import (
	"context"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/foundation/pkg/csrf"
	"github.com/MustardSeedNetworks/foundation/pkg/session"
	"github.com/MustardSeedNetworks/foundation/pkg/stepup"

	alertdelivery "github.com/MustardSeedNetworks/seed/internal/alerts/delivery"
	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/gateway"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/discovery/learn"
	"github.com/MustardSeedNetworks/seed/internal/discovery/promote"
	"github.com/MustardSeedNetworks/seed/internal/engine"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/netif"
)

// ExportSplitCIDR exposes splitCIDR for testing.
func ExportSplitCIDR(addr string) [2]string {
	return splitCIDR(addr)
}

// ExportIsIPv4Address exposes isIPv4Address for testing.
func ExportIsIPv4Address(addr string) bool {
	return isIPv4Address(addr)
}

// ExportParsePrefix exposes parsePrefix for testing.
func ExportParsePrefix(s string) int {
	return parsePrefix(s)
}

// ExportIsLinkLocal exposes isLinkLocal for testing.
func ExportIsLinkLocal(addr string) bool {
	return isLinkLocal(addr)
}

// ExportIsUniqueLocal exposes isUniqueLocal for testing.
func ExportIsUniqueLocal(addr string) bool {
	return isUniqueLocal(addr)
}

// IPAddrInfo represents parsed IP address information for testing.
type IPAddrInfo struct {
	IsIPv4  bool
	Address string
	Subnet  string
	Prefix  int
	Scope   string
	Source  string
}

// ExportParseIPAddress exposes parseIPAddress for testing.
func ExportParseIPAddress(addr string) IPAddrInfo {
	result := parseIPAddress(addr)
	return IPAddrInfo{
		IsIPv4:  result.isIPv4,
		Address: result.address,
		Subnet:  result.subnet,
		Prefix:  result.prefix,
		Scope:   result.scope,
		Source:  result.source,
	}
}

// ExportGetTestStatus exposes getTestStatus for testing.
func ExportGetTestStatus(latencyMs float64, warningMs, criticalMs int64) string {
	return getTestStatus(latencyMs, warningMs, criticalMs)
}

// GetInterfaceFromRequest exports getInterfaceFromRequest for testing.
func (s *Server) GetInterfaceFromRequest(r *http.Request) string {
	return s.getInterfaceFromRequest(r)
}

// ExportValidateIperfClientRequest exposes validateIperfClientRequest for testing.
func ExportValidateIperfClientRequest(req *IperfClientRequest) error {
	return validateIperfClientRequest(req)
}

// ExportParseCSV exposes parseCSV for testing.
func ExportParseCSV(s string) []string {
	return parseCSV(s)
}

// ExportIsValidOctet exposes isValidOctet for testing.
func ExportIsValidOctet(s string) bool {
	return isValidOctet(s)
}

// ExportBodyLimitMiddleware exposes bodyLimitMiddleware for testing.
func ExportBodyLimitMiddleware(next http.Handler) http.Handler {
	return bodyLimitMiddleware(next)
}

// HandleStatus exports handleStatus for testing.
func (s *Server) HandleStatus(w http.ResponseWriter, r *http.Request) {
	s.handleStatus(w, r)
}

// HandleBuildVersion exports the /__version handler for testing.
func (s *Server) HandleBuildVersion(w http.ResponseWriter, r *http.Request) {
	s.buildVersionHandler().ServeHTTP(w, r)
}

// HandleClientLogs exports handleClientLogs for testing.
func (s *Server) HandleClientLogs(w http.ResponseWriter, r *http.Request) {
	s.handleClientLogs(w, r)
}

// HandleLogsRecent exports handleLogsRecent for testing.
func (s *Server) HandleLogsRecent(w http.ResponseWriter, r *http.Request) {
	s.handleLogsRecent(w, r)
}

// HandleExport exports handleExport for testing.
func (s *Server) HandleExport(w http.ResponseWriter, r *http.Request) {
	s.handleExport(w, r)
}

// SetConfig sets the server config for testing.
func (s *Server) SetConfig(cfg *config.Config) {
	s.config = cfg
	s.wireConfigBackupsForTest()
}

// SetConfigPath sets the server config path for testing.
func (s *Server) SetConfigPath(path string) {
	s.configPath = path
	s.wireConfigBackupsForTest()
}

// wireConfigBackupsForTest builds the config-backups use-case once both the
// config and its path are set, mirroring NewServer's wiring for the bare-Server
// test harnesses.
func (s *Server) wireConfigBackupsForTest() {
	if s.config != nil && s.configPath != "" {
		s.configBackups = app.NewConfigBackups(s.config, s.configPath,
			func() *alertdelivery.Manager { return s.alertDelivery })
	}
}

// InitServices initializes the minimal services for testing.
// This should be called before using a bare &Server{} in tests.
func (s *Server) InitServices() {
	if s.engines == nil {
		s.engines = engine.NewRegistry(nil)
	}
}

// HandleConfigVersion exports handleConfigVersion for testing.
func (s *Server) HandleConfigVersion(w http.ResponseWriter, r *http.Request) {
	s.handleConfigVersion(w, r)
}

// HandleConfigBackups exports handleConfigBackups for testing.
func (s *Server) HandleConfigBackups(w http.ResponseWriter, r *http.Request) {
	s.handleConfigBackups(w, r)
}

// HandleConfigBackupCreate exports handleConfigBackupCreate for testing.
func (s *Server) HandleConfigBackupCreate(w http.ResponseWriter, r *http.Request) {
	s.handleConfigBackupCreate(w, r)
}

// HandleConfigRestore exports handleConfigRestore for testing.
func (s *Server) HandleConfigRestore(w http.ResponseWriter, r *http.Request) {
	s.handleConfigRestore(w, r)
}

// HandleConfigBackupDelete exports handleConfigBackupDelete for testing.
func (s *Server) HandleConfigBackupDelete(w http.ResponseWriter, r *http.Request) {
	s.handleConfigBackupDelete(w, r)
}

// HandleRefreshToken exports handleRefreshToken for testing.
func (s *Server) HandleRefreshToken(w http.ResponseWriter, r *http.Request) {
	s.handleRefreshToken(w, r)
}

// HandleLogout exports handleLogout for testing.
func (s *Server) HandleLogout(w http.ResponseWriter, r *http.Request) {
	s.handleLogout(w, r)
}

// HandleSetupComplete exports handleSetupComplete for testing.
func (s *Server) HandleSetupComplete(w http.ResponseWriter, r *http.Request) {
	s.handleSetupComplete(w, r)
}

// HandleSetupStatus exports handleSetupStatus for testing.
func (s *Server) HandleSetupStatus(w http.ResponseWriter, r *http.Request) {
	s.handleSetupStatus(w, r)
}

// Mux returns every route as a signed-in browser session reaches it, for tests
// that exercise a handler rather than the auth chain. A request that carries no
// credential gets a session JWT for the identity already on its context
// (newAuthedRequest's username), or "admin", plus that session's CSRF token, so
// it passes Auth and CSRF the way the UI's requests do, and a password step-up
// for that session, so a host action reaches its handler. Handler() is the
// chain unmodified; tests of authentication, CSRF and step-up use it.
func (s *Server) Mux() http.Handler {
	routes := s.routes.Handler()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token, _ := auth.GetTokenFromRequest(r); token == "" && !auth.IsAPITokenAuth(r.Context()) {
			username := auth.UsernameFromContext(r.Context())
			if username == "" {
				username = "admin"
			}
			jwt, err := s.authManager().GenerateToken(r.Context(), username)
			if err != nil {
				panic("Mux: minting a test session for " + username + ": " + err.Error())
			}
			r.Header.Set("Authorization", "Bearer "+jwt)
			csrfToken, err := s.csrfManager().GetOrCreate(auth.GetSessionIDFromRequest(r))
			if err != nil {
				panic("Mux: minting a CSRF token: " + err.Error())
			}
			r.Header.Set("X-Csrf-Token", csrfToken)
			grant, _, err := s.stepUps.GrantVerified(r.Context(), session.Claims{
				Username:  username,
				SessionID: auth.GetSessionIDFromRequest(r),
				Kind:      session.KindBrowser,
			}, func(context.Context) error { return nil })
			if err != nil {
				panic("Mux: granting a step-up: " + err.Error())
			}
			r.Header.Set(stepUpHeader, grant)
		}
		routes.ServeHTTP(w, r)
	})
}

// withRouteDeps gives a hand-built Server what the route registry needs to
// register and serve: the auth manager that mints and checks Mux's test
// sessions, the CSRF manager, the step-up store and the endpoint limiter.
func (s *Server) withRouteDeps(t *testing.T) {
	t.Helper()
	s.authMgr = auth.NewManager("", "", "")
	s.csrf = csrf.NewManager()
	s.hashGuard = newHashGuard()
	s.stepUps = stepup.New(nil, nil)
	s.endpointLimiter = newEndpointLimiter()
	t.Cleanup(func() {
		s.authMgr.Stop()
		s.csrf.Stop()
	})
}

// HandleRecoveryStatus exports handleRecoveryStatus for testing.
func (s *Server) HandleRecoveryStatus(w http.ResponseWriter, r *http.Request) {
	s.handleRecoveryStatus(w, r)
}

// HandleRecoveryComplete exports handleRecoveryComplete for testing.
func (s *Server) HandleRecoveryComplete(w http.ResponseWriter, r *http.Request) {
	s.handleRecoveryComplete(w, r)
}

// UseRecovery gives s a recovery directory under a test directory and
// returns that directory.
func UseRecovery(t *testing.T, s *Server) string {
	t.Helper()
	dir := t.TempDir()
	rec, err := newRecovery(dir)
	if err != nil {
		t.Fatalf("recovery: %v", err)
	}
	s.recovery = rec
	return filepath.Join(dir, recoveryDirName)
}

// RequestRecoveryToken creates the trigger in s's recovery directory, polls it
// the way the status endpoint does, and returns the token as the operator
// reads it from the file.
func RequestRecoveryToken(t *testing.T, s *Server) string {
	t.Helper()
	dir := UseRecovery(t, s)
	if err := os.WriteFile(filepath.Join(dir, "recover"), nil, 0o600); err != nil {
		t.Fatalf("create trigger: %v", err)
	}
	window, active := pollRecovery(s.recovery)
	if !active {
		t.Fatal("trigger did not open a recovery window")
	}
	raw, err := os.ReadFile(window.Path)
	if err != nil {
		t.Fatalf("read recovery token: %v", err)
	}
	return strings.TrimSpace(string(raw))
}

// HandleSettings exports handleSettings for testing.
func (s *Server) HandleSettings(w http.ResponseWriter, r *http.Request) {
	s.handleSettings(w, r)
}

// HandleSettingsDefaults exports handleSettingsDefaults for testing.
func (s *Server) HandleSettingsDefaults(w http.ResponseWriter, r *http.Request) {
	s.handleSettingsDefaults(w, r)
}

// HandleLinkSettings exports handleLinkSettings for testing.
func (s *Server) HandleLinkSettings(w http.ResponseWriter, r *http.Request) {
	s.handleLinkSettings(w, r)
}

// HandleCableTestSettings exports handleCableTestSettings for testing.
func (s *Server) HandleCableTestSettings(w http.ResponseWriter, r *http.Request) {
	s.handleCableTestSettings(w, r)
}

// Config returns the server's config for testing.
func (s *Server) Config() *config.Config {
	return s.config
}

// ExportReadLastLines exposes readLastLines for testing.
func ExportReadLastLines(path string, maxBytes int64, maxLines int) ([]string, error) {
	return readLastLines(path, maxBytes, maxLines)
}

// ExportNormalizeSPAPath exposes normalizeSPAPath for testing.
func ExportNormalizeSPAPath(path string) string {
	return normalizeSPAPath(path)
}

// ExportIsAPIRoute exposes isAPIRoute for testing.
func ExportIsAPIRoute(path string) bool {
	return isAPIRoute(path)
}

// ExportDecodeJSONStrict exposes decodeJSONStrict for testing.
func ExportDecodeJSONStrict(w http.ResponseWriter, r *http.Request, dst any, maxSize int64) bool {
	return decodeJSONStrict(w, r, dst, maxSize)
}

// ExportValidateStruct exposes validateStruct for testing.
func ExportValidateStruct(
	w http.ResponseWriter,
	r *http.Request,
	dto any,
	localizer *i18n.Localizer,
) bool {
	return validateStruct(w, r, dto, localizer)
}

// HandleEngineDiscovery exports handleEngineDiscovery for testing.
func (s *Server) HandleEngineDiscovery(w http.ResponseWriter, r *http.Request) {
	s.handleEngineDiscovery(w, r)
}

// HandleEngineScan exports handleEngineScan for testing.
func (s *Server) HandleEngineScan(w http.ResponseWriter, r *http.Request) {
	s.handleEngineScan(w, r)
}

// HandleEngineQuickScan exports handleEngineQuickScan for testing.
func (s *Server) HandleEngineQuickScan(w http.ResponseWriter, r *http.Request) {
	s.handleEngineQuickScan(w, r)
}

// HandleEngineFullScan exports handleEngineFullScan for testing.
func (s *Server) HandleEngineFullScan(w http.ResponseWriter, r *http.Request) {
	s.handleEngineFullScan(w, r)
}

// HandleEngineStats exports handleEngineStats for testing.
func (s *Server) HandleEngineStats(w http.ResponseWriter, r *http.Request) {
	s.handleEngineStats(w, r)
}

// HandleEngineCapabilities exports handleEngineCapabilities for testing.
func (s *Server) HandleEngineCapabilities(w http.ResponseWriter, r *http.Request) {
	s.handleEngineCapabilities(w, r)
}

// HandleEngineDevice exports handleEngineDevice for testing.
func (s *Server) HandleEngineDevice(w http.ResponseWriter, r *http.Request) {
	s.handleEngineDevice(w, r)
}

// ExportAPIVersionPrefix exposes the API version prefix for testing.
const ExportAPIVersionPrefix = APIVersionPrefix

// ExportEngineDiscoveryResponse exposes EngineDiscoveryResponse for testing.
type ExportEngineDiscoveryResponse = EngineDiscoveryResponse

// GetEngine returns the discovery engine for testing.
func (s *Server) GetEngine() any {
	return s.discoveryEng
}

// SetLicenseManagerForTest replaces the server's license manager.
//
// NewServer builds its manager with license.NewManager(), which persists
// activation state in the real user config directory. A test that activates or
// starts a trial through it writes to the developer's machine and leaks the
// grant into every later test in the run. Tests pass a manager built with
// license.NewManagerWithDir(t.TempDir()) instead.
func (s *Server) SetLicenseManagerForTest(m *license.Manager) {
	s.licenseMgr = m
}

// ExportGetSystemDNS exposes getSystemDNS for testing.
func ExportGetSystemDNS() []string {
	return getSystemDNS()
}

// GatewayTesterInterface reports the interface gateway detection is scoped to.
func (s *Server) GatewayTesterInterface() string {
	if s.gatewayTester() == nil {
		return ""
	}
	return s.gatewayTester().GetInterface()
}

// ExportCategorizeInterfaces exposes categorizeInterfaces for testing.
func ExportCategorizeInterfaces(
	interfaces []*netif.InterfaceInfo, current string,
) CategorizedInterfacesResponse {
	return categorizeInterfaces(interfaces, current)
}

// ExportDeviceViews exposes deviceViews for testing.
func ExportDeviceViews(devices []*discovery.DiscoveredDevice) []learn.Device {
	return deviceViews(devices)
}

// ExportPromotionViews exposes promotionViews for testing.
func ExportPromotionViews(devices []*discovery.DiscoveredDevice) []promote.Device {
	return promotionViews(devices)
}

// ExportLocalPrefixes exposes localPrefixes for testing.
func ExportLocalPrefixes(subnet string) []netip.Prefix {
	return localPrefixes(subnet)
}

// DNSTesterInterface reports the interface the resolvers are scoped to.
func (s *Server) DNSTesterInterface() string {
	if s.dnsTester() == nil {
		return ""
	}
	return s.dnsTester().GetInterface()
}

// ExportCollectDNSData exposes the DNS payload the WebSocket broadcast sends.
func (s *Server) ExportCollectDNSData() map[string]any {
	return s.collectDNSData()
}

// ExportHostRoutesVia exposes hostRoutesVia for testing.
func ExportHostRoutesVia(
	iface string,
	read func() ([]gateway.RouteInfo, error),
) []learn.HostRoute {
	return hostRoutesVia(iface, read)
}

// UseSetupCodes gives s a setup-code manager in a test directory, with no
// code issued yet.
func UseSetupCodes(t *testing.T, s *Server) {
	t.Helper()
	codes, err := newSetupCodes(t.TempDir())
	if err != nil {
		t.Fatalf("setup codes: %v", err)
	}
	s.setupCodes = codes
}

// IssueSetupToken issues s's setup code into a test directory and returns it
// as the operator reads it from the file.
func IssueSetupToken(t *testing.T, s *Server) string {
	t.Helper()
	UseSetupCodes(t, s)
	issued, err := s.setupCodes.Issue()
	if err != nil {
		t.Fatalf("issue setup code: %v", err)
	}
	raw, err := os.ReadFile(issued.Path)
	if err != nil {
		t.Fatalf("read setup code: %v", err)
	}
	return strings.TrimSpace(string(raw))
}

// ApproveInterfacesForTest gives s an approvals file of the test's own that
// approves names, as an administrator would.
func ApproveInterfacesForTest(t testing.TB, s *Server, names ...string) {
	t.Helper()
	s.interfaces = ifapproval.Own(filepath.Join(t.TempDir(), ifapproval.FileName))
	for _, name := range names {
		if _, err := s.interfaces.Approve(context.Background(), name); err != nil {
			t.Fatalf("approve %s: %v", name, err)
		}
	}
}

// MustNewServer builds a Server from d and fails the test on a construction
// error; it registers no cleanup, so the caller still owns Close. A test that
// names no approvals store gets an empty one of its own, never the host's.
func MustNewServer(t testing.TB, d Deps) *Server {
	t.Helper()
	if d.Interfaces.Path() == "" {
		d.Interfaces = ifapproval.Own(filepath.Join(t.TempDir(), ifapproval.FileName))
	}
	s, err := NewServer(d)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	return s
}
