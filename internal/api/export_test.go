package api

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/csrf"
	"github.com/MustardSeedNetworks/roots/pkg/session"
	"github.com/MustardSeedNetworks/roots/pkg/stepup"
	"github.com/MustardSeedNetworks/roots/pkg/totp"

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
	"github.com/MustardSeedNetworks/seed/internal/identity/mfa"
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

// SetUpdateDir gives the server the update data directory setup writes its
// update choice to; a daemon always has one.
func (s *Server) SetUpdateDir(dir string) {
	s.updates = &updater{dir: dir}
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

// The session cookie names, for tests that look for them on a response.
const (
	CookieAccess  = sessionCookiePrefix + "_access"
	CookieRefresh = sessionCookiePrefix + "_refresh"
)

// TestSession opens a browser session for username the way a completed
// sign-in does, for tests that need a real access or refresh token.
func (s *Server) TestSession(t testing.TB, username string) session.Tokens {
	t.Helper()
	tokens, err := s.sessions.Start(username)
	if err != nil {
		t.Fatalf("start a session for %q: %v", username, err)
	}
	return tokens
}

// TestAccessToken is TestSession's access token, for a Bearer header.
func (s *Server) TestAccessToken(t testing.TB, username string) string {
	t.Helper()
	return s.TestSession(t, username).Access
}

// AuthenticateSession verifies an access token the way the session middleware
// does.
func (s *Server) AuthenticateSession(access string) (session.Claims, error) {
	return s.sessions.Authenticate(access)
}

// RefreshSession redeems a refresh token the way /auth/refresh does.
func (s *Server) RefreshSession(refresh string) (session.Tokens, error) {
	return s.sessions.Refresh(refresh)
}

// TestCSRFToken is the CSRF token the server hands the session access names.
func (s *Server) TestCSRFToken(t testing.TB, access string) string {
	t.Helper()
	token, err := s.csrfManager().GetOrCreate(csrf.SessionKey(access))
	if err != nil {
		t.Fatalf("mint a CSRF token: %v", err)
	}
	return token
}

// SetTOTPClock makes TOTP codes verify against now, so a test can step time
// past the replay guard instead of waiting out a 30-second period, and a
// staged enrolment expires against the same clock.
func (s *Server) SetTOTPClock(now func() time.Time) {
	s.totpCodes = totp.NewVerifier(now)
	s.totpEnrolments = newTOTPEnrolments(now)
}

// StagedTOTPSecret returns a function reading the secret the session access
// names has staged, empty when none, which still answers once that session has
// ended.
func (s *Server) StagedTOTPSecret(t testing.TB, access string) func() string {
	t.Helper()
	claims, err := s.sessions.Authenticate(access)
	if err != nil {
		t.Fatalf("read the session: %v", err)
	}
	return func() string {
		secret, _ := s.totpEnrolments.secretFor(claims.Username, claims.SessionID)
		return secret
	}
}

// UseTestKeyring gives the server a credential keyring in a directory of the
// test's own, which storing a TOTP secret needs.
func (s *Server) UseTestKeyring(t testing.TB) {
	t.Helper()
	if err := s.config.InitCredentialKeyring(t.TempDir()); err != nil {
		t.Fatalf("create a credential keyring: %v", err)
	}
}

// MFAStore is the store the MFA handlers use: secrets go in and come out
// unsealed.
func (s *Server) MFAStore() mfa.Store {
	return s.identityMFA
}

// Mux returns every route as a signed-in browser session reaches it, for tests
// that exercise a handler rather than the auth chain. A request that carries no
// credential gets a session for the identity already on its context
// (newAuthedRequest's username), or "admin", plus that session's CSRF token, so
// it passes Auth and CSRF the way the UI's requests do, and a password step-up
// for that session, so a host action reaches its handler. Handler() is the
// chain unmodified; tests of authentication, CSRF and step-up use it.
func (s *Server) Mux() http.Handler {
	routes := s.routes.Handler()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := s.sessions.AccessToken(r); !ok && !auth.IsAPITokenAuth(r.Context()) {
			s.signInForMux(r)
		}
		routes.ServeHTTP(w, r)
	})
}

// signInForMux gives r a session for the identity on its context, or "admin",
// with that session's CSRF token and a step-up.
func (s *Server) signInForMux(r *http.Request) {
	username := auth.UsernameFromContext(r.Context())
	if username == "" {
		username = "admin"
	}
	tokens, err := s.sessions.Start(username)
	if err != nil {
		panic("Mux: starting a test session for " + username + ": " + err.Error())
	}
	r.Header.Set("Authorization", "Bearer "+tokens.Access)
	csrfToken, err := s.csrfManager().GetOrCreate(csrf.SessionKey(tokens.Access))
	if err != nil {
		panic("Mux: minting a CSRF token: " + err.Error())
	}
	r.Header.Set("X-Csrf-Token", csrfToken)
	claims, err := s.sessions.Authenticate(tokens.Access)
	if err != nil {
		panic("Mux: reading the test session: " + err.Error())
	}
	grant, _, err := s.stepUps.GrantVerified(r.Context(), claims, func(context.Context) error { return nil })
	if err != nil {
		panic("Mux: granting a step-up: " + err.Error())
	}
	r.Header.Set(stepUpHeader, grant)
}

// withRouteDeps gives a hand-built Server what the route registry needs to
// register and serve: the auth manager and session manager behind Mux's test
// sessions, the CSRF manager, the step-up store and the endpoint limiter.
func (s *Server) withRouteDeps(t *testing.T) {
	t.Helper()
	s.authMgr = auth.NewManager("", "")
	s.csrf = csrf.NewManager()
	sessions, err := newSessions(s.testEpoch, s.csrf)
	if err != nil {
		t.Fatalf("session manager: %v", err)
	}
	s.sessions = sessions
	s.sessionClient = s.testSessionClient
	s.totpCodes = totp.NewVerifier(nil)
	s.totpEnrolments = newTOTPEnrolments(nil)
	s.hashGuard = newHashGuard()
	s.stepUps = stepup.New(nil, nil)
	s.endpointLimiter = newEndpointLimiter()
	t.Cleanup(s.csrf.Stop)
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
// MustNewServer already roots the server's own manager in a temp directory;
// this is for a test that needs to hold the manager it activates.
func (s *Server) SetLicenseManagerForTest(m *license.Manager) {
	s.licenseMgr = m
}

// UseProLicenseForTest runs the server on a Pro license of the test's own.
func (s *Server) UseProLicenseForTest(t *testing.T) {
	t.Helper()
	s.licenseMgr = licenseManagerAt(t, license.TierPro)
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

// BreakSetupCodes gives s a setup-code manager whose directory is a file, so
// the next code it issues cannot be written, and returns the path to remove.
func BreakSetupCodes(t *testing.T, s *Server) string {
	t.Helper()
	dataDir := t.TempDir()
	codes, err := newSetupCodes(dataDir)
	if err != nil {
		t.Fatalf("setup codes: %v", err)
	}
	dir := SetupCodeDir(dataDir)
	if err = os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s.setupCodes = codes
	return dir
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

// NameInterfacesForTest lets s have interfaces with these names beside the real ones.
func NameInterfacesForTest(s *Server, names ...string) {
	s.listInterfaces = func() ([]net.Interface, error) {
		interfaces, err := net.Interfaces()
		for _, name := range names {
			interfaces = append(interfaces, net.Interface{Name: name})
		}
		return interfaces, err
	}
}

// ApproveInterfacesForTest gives s an approvals file of the test's own that
// approves names, as an administrator would. The computer has them, too.
func ApproveInterfacesForTest(t testing.TB, s *Server, names ...string) {
	t.Helper()
	s.interfaces = ifapproval.OwnNames(filepath.Join(t.TempDir(), ifapproval.FileName))
	NameInterfacesForTest(s, names...)
	for _, name := range names {
		if _, err := s.interfaces.Approve(context.Background(), name); err != nil {
			t.Fatalf("approve %s: %v", name, err)
		}
	}
}

// initTestKeyring gives cfg the credential keyring startup loads.
func initTestKeyring(t testing.TB, cfg *config.Config) {
	t.Helper()
	if err := cfg.InitCredentialKeyring(t.TempDir()); err != nil {
		t.Fatalf("InitCredentialKeyring: %v", err)
	}
}

// MustNewServer builds a Server from d and fails the test on a construction
// error. The caller still owns Close; only the maintenance loop is stopped here,
// so it never logs into a later test or outlives the test's database. A test that
// names no approvals store, data directory or license directory gets an empty
// one of its own, never the host's.
func MustNewServer(t testing.TB, d Deps) *Server {
	t.Helper()
	if d.Interfaces.Path() == "" {
		d.Interfaces = ifapproval.Own(filepath.Join(t.TempDir(), ifapproval.FileName))
	}
	if d.DataDir == "" {
		d.DataDir = t.TempDir()
	}
	if d.LicenseDir == "" {
		d.LicenseDir = t.TempDir()
	}
	if d.Config != nil {
		if _, err := d.Config.CredentialKeyring(); err != nil {
			initTestKeyring(t, d.Config)
		}
	}
	s, err := NewServer(d)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	t.Cleanup(func() { s.stopMaintenance(context.Background()) })
	if d.Persistence == nil {
		// With no database a real server admits no session, so a test of its
		// handlers gets the test server's sessions and routes over them.
		sessions, sessionsErr := newSessions(s.testEpoch, s.csrf)
		if sessionsErr != nil {
			t.Fatalf("session manager: %v", sessionsErr)
		}
		s.sessions = sessions
		s.sessionClient = s.testSessionClient
		s.setupRoutes()
	}
	return s
}

// CaptureLogs runs fn with the global logger writing JSON to a buffer and
// returns the records, for tests outside the package.
func CaptureLogs(t *testing.T, fn func()) []map[string]any {
	t.Helper()
	return captureLogs(t, fn)
}

// PasskeyUserHandle is the WebAuthn user handle of the account with rowID.
func PasskeyUserHandle(rowID int64) []byte { return userHandleFromID(rowID) }
