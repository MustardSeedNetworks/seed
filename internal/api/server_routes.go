package api

// server_routes.go contains the HTTP route table: setupRoutes plus the
// per-capability setup helpers (core auth/settings, API tokens, path,
// topology) and the SSE + static file fallback. The telemetry, security,
// Wi-Fi and reporting tables are in server_routes_telemetry.go,
// server_routes_security.go, server_routes_wifi.go and
// server_routes_reporting.go.

import (
	"net/http"
	"slices"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver/route"

	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// setupRoutes registers every route on one Registrar. Auth and CSRF are
// declared per route: Auth on every /api route except the pre-session steps
// (sign-in, refresh, first-run setup, recovery, the OAuth handshake), CSRF on
// every authenticated route that takes a state-changing method except logout
// and the client log sink.
func (s *Server) setupRoutes() {
	s.routes = s.newRegistrar()
	get := []string{http.MethodGet}
	probe := []string{http.MethodGet, http.MethodHead}
	s.routes.RegisterAll([]route.Route{
		{Path: "/__version", Handler: s.buildVersionHandler().ServeHTTP, Methods: get},
		// Probes for load balancers and orchestrators, public like /__version.
		// Neither answers with anything beyond a status and a fixed reason.
		{Path: "/health/live", Handler: s.handleHealthLive, Methods: probe},
		{Path: "/health/ready", Handler: s.handleHealthReady, Methods: probe},
		// The route-policy manifest (ADR-0002): a deployment and audit
		// surface like /__version, naming no secret.
		{Path: "/__capabilities", Handler: s.routes.ServeManifest, Methods: get},
		// Public like /__version: the certificate is what the TLS handshake
		// already sends, and the warning it clears comes before sign-in.
		{
			Path: APIVersionPrefix + "/certificate", Handler: s.handleCertificateDownload,
			Methods: get, Limiter: limitEndpoint,
		},
	})
	s.setupCoreRoutes()
	s.setupAPITokenRoutes()
	s.setupTelemetryRoutes()
	s.setupSecurityRoutes()
	s.setupPathRoutes()
	s.setupWiFiRoutes()
	s.setupReportingRoutes()
	s.setupTopologyRoutes()
	s.routes.RegisterAll(slices.Concat(
		s.fleetRoutes(),
		s.alertRoutes(),
		s.vulnerabilityRoutes(),
		s.flowRoutes(),
		s.dashboardRoutes(),
		s.jobsRoutes(),
		s.captureRoutes(),
		s.targetNetworkRoutes(),
		s.interfaceStatsRoutes(),
		s.metricsRoutes(),
		s.tftpRoutes(),
		s.deviceConfigRoutes(),
		s.deviceConfigPushRoutes(),
		s.deviceImageRoutes(),
		s.wmiRoutes(),
		s.ipamRoutes(),
		s.lifecycleRoutes(),
		s.ipSLARoutes(),
		s.deviceGroupRoutes(),
		s.autotestResultRoutes(),
		s.integrationRoutes(),
		s.updateRoutes(),
	))
	s.setupSSEAndStatic()
}

// setupTopologyRoutes registers the Stage A5.1 read-only topology
// endpoints. All are GET-only and run through the same JWT/PAT auth
// middleware as the rest of /api/v1.
func (s *Server) setupTopologyRoutes() {
	op := roles.Operator
	get := []string{http.MethodGet}
	getPost := []string{http.MethodGet, http.MethodPost}
	getPutDelete := []string{http.MethodGet, http.MethodPut, http.MethodDelete}
	s.routes.RegisterAll([]route.Route{
		{Path: APIVersionPrefix + "/topology/nodes", Handler: s.handleTopologyNodes, Methods: get, Auth: true},
		{
			Path:    APIVersionPrefix + "/topology/nodes/{nodeId}",
			Handler: s.handleTopologyNodeByID,
			Methods: get,
			Auth:    true,
		},
		{Path: APIVersionPrefix + "/topology/links", Handler: s.handleTopologyLinks, Methods: get, Auth: true},
		{Path: APIVersionPrefix + "/topology/arp", Handler: s.handleTopologyARP, Methods: get, Auth: true},
		// This device's own neighbour cache, not a remote node's (#328). The
		// path deliberately does not sit under /topology/ — the two are easy
		// to confuse and answer different questions.
		{
			Path:    APIVersionPrefix + "/network/neighbours",
			Handler: s.handleNeighbourCache,
			Methods: get,
			Auth:    true,
		},
		// A5.3 polling targets CRUD: both writeGated (collection accepts POST).
		{
			Path:    APIVersionPrefix + "/polling-targets",
			Handler: s.handlePollingTargets,
			Methods: getPost,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    APIVersionPrefix + "/polling-targets/{targetId}",
			Handler: s.handlePollingTargetByID,
			Methods: getPutDelete,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		// Those that a scan found on another network, together.
		{
			Path:    APIVersionPrefix + "/polling-targets/delete-elsewhere",
			Handler: s.handlePollingTargetsElsewhere,
			Methods: []string{http.MethodPost},
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    APIVersionPrefix + "/polling-targets/{targetId}/everywhere",
			Handler: s.handlePollingTargetEverywhere,
			Methods: []string{http.MethodPost},
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		// One poll now, the target form's "Test target" (#2523). Rate-limited:
		// each call is an outbound SNMP conversation.
		{
			Path:    APIVersionPrefix + "/polling-targets/{targetId}/poll",
			Handler: s.handlePollingTargetPoll,
			Methods: []string{http.MethodPost},
			Scope:   op,
			Limiter: limitEndpoint,
			Auth:    true,
			CSRF:    true,
		},
		// The MIB browser (P-E5): walk any subtree of the target. Rate-limited
		// like poll-now, since each call is an outbound SNMP conversation.
		{
			Path:    APIVersionPrefix + "/polling-targets/{targetId}/walk",
			Handler: s.handlePollingTargetWalk,
			Methods: []string{http.MethodPost},
			Scope:   op,
			Limiter: limitEndpoint,
			Auth:    true,
			CSRF:    true,
		},
		// Device-credential vault CRUD (#1799). Operator+ on the mutating
		// routes, matching /polling-targets: a credential is polling
		// configuration, and an operator who can add targets but not the
		// credentials they reference cannot do the job. Secrets go in and
		// never come back out.
		{
			Path:    APIVersionPrefix + "/device-credentials",
			Handler: s.handleDeviceCredentials,
			Methods: getPost,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    APIVersionPrefix + "/device-credentials/{credentialId}",
			Handler: s.handleDeviceCredentialByID,
			Methods: getPutDelete,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		// A5.8 read-only engine registry surface.
		{Path: APIVersionPrefix + "/engines", Handler: s.handleEngines, Methods: get, Auth: true},
		// A5.10 alert rules: writeGated. Replacing the whole set, the
		// built-ins included, is admin (D-SEED-172).
		{
			Path:    APIVersionPrefix + "/alert-rules",
			Handler: s.handleAlertRules,
			Methods: getPost,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    http.MethodPut + " " + APIVersionPrefix + "/alert-rules",
			Handler: s.handleAlertRules,
			Scope:   roles.Admin,
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    APIVersionPrefix + "/alert-rules/{ruleId}",
			Handler: s.handleAlertRuleByID,
			Methods: getPutDelete,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
	})
}

// setupAPITokenRoutes registers the Phase D-2 personal-access-token
// endpoints and the read-only license status endpoint the UI uses to
// know whether the mint button should be enabled. Every write here that grants
// or withdraws access needs a step-up (D-SEED-167): on the route where all its
// methods do, in the handler otherwise. TestEveryIdentityWriteIsClassified
// fails for a route that has neither a step-up nor a stated reason.
func (s *Server) setupAPITokenRoutes() {
	op := roles.Operator
	get := []string{http.MethodGet}
	getPost := []string{http.MethodGet, http.MethodPost}
	del := []string{http.MethodDelete}
	getPatchDelete := []string{http.MethodGet, http.MethodPatch, http.MethodDelete}
	s.routes.RegisterAll([]route.Route{
		{
			Path:    APIVersionPrefix + "/tokens",
			Handler: s.handleAPITokens,
			Methods: getPost,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    APIVersionPrefix + "/tokens/{tokenId}",
			Handler: s.requireStepUp(s.handleAPITokenRevoke),
			Methods: del,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		{Path: APIVersionPrefix + "/license", Handler: s.handleLicenseStatus, Methods: get, Auth: true},
		{
			Path:         APIVersionPrefix + "/license/activate",
			Handler:      s.handleLicenseActivate,
			MaxBodyBytes: MaxBodySizeLicense,
			Methods:      []string{http.MethodPost},
			Scope:        roles.Admin,
			Limiter:      limitEndpoint,
			Auth:         true,
			CSRF:         true,
		},
		{
			Path:         APIVersionPrefix + "/license/trial",
			Handler:      s.handleLicenseTrial,
			MaxBodyBytes: MaxBodySizeLicense,
			Methods:      []string{http.MethodPost},
			Scope:        roles.Admin,
			Limiter:      limitEndpoint,
			Auth:         true,
			CSRF:         true,
		},
		// Users CRUD (#1191): the literal /users/me out-ranks /users/{username}.
		// POST /users is admin-only AND Pro-gated, enforced inside the handler so the
		// response carries the right role or licence refusal.
		// The audit trail is admin-only, enforced inside the handler as the
		// user list is.
		{Path: APIVersionPrefix + "/audit", Handler: s.handleAuditTrail, Methods: get, Auth: true},
		{Path: APIVersionPrefix + "/users/me", Handler: s.handleCurrentUser, Methods: get, Auth: true},
		{Path: APIVersionPrefix + "/users", Handler: s.handleUsers, Methods: getPost, Auth: true, CSRF: true},
		{
			Path:    APIVersionPrefix + "/users/{username}",
			Handler: s.handleUserByName,
			Methods: getPatchDelete,
			Auth:    true,
			CSRF:    true,
		},
		// Linking a single sign-on identity to a local account (§33): admin
		// and Pro, like every other single sign-on write.
		{
			Path:    APIVersionPrefix + "/users/{username}/sso-identity",
			Handler: s.requireStepUp(s.handleSSOIdentity),
			Methods: []string{http.MethodPut, http.MethodDelete},
			Scope:   roles.Admin,
			Feature: featureSSO,
			Auth:    true,
			CSRF:    true,
		},
	})
}

// setupCoreRoutes registers auth, settings, config, and setup routes.
func (s *Server) setupCoreRoutes() {
	op := roles.Operator
	get := []string{http.MethodGet}
	post := []string{http.MethodPost}
	del := []string{http.MethodDelete}
	getPut := []string{http.MethodGet, http.MethodPut}
	getPost := []string{http.MethodGet, http.MethodPost}
	getPutDel := []string{http.MethodGet, http.MethodPut, http.MethodDelete}
	authBody := MaxBodySizeAuth  // 1 KB — auth payloads are tiny.
	cfgBody := MaxBodySizeConfig // 64 KB — settings/config JSON.
	passkeyBody := MaxBodySizePasskey
	s.routes.RegisterAll([]route.Route{
		{
			Path:         APIVersionPrefix + "/auth/login",
			Handler:      s.handleLogin,
			Methods:      post,
			MaxBodyBytes: authBody,
		},
		{
			// Re-enter the password before a host action (stepup.go). Behind
			// Auth and CSRF: it confirms a session that already exists.
			Path:         APIVersionPrefix + "/auth/step-up",
			Handler:      s.handleStepUp,
			Methods:      post,
			MaxBodyBytes: authBody,
			Auth:         true,
			CSRF:         true,
		},
		{
			// How the caller confirms a host action: a password, or a fresh
			// sign-in at the identity provider for an account single sign-on
			// created (stepup_sso.go).
			Path:    APIVersionPrefix + "/auth/step-up/method",
			Handler: s.handleStepUpMethod,
			Methods: get,
			Auth:    true,
			Limiter: limitStepUpSSO,
		},
		{
			Path:         APIVersionPrefix + "/auth/step-up/sso",
			Handler:      s.handleStepUpSSOStart,
			Methods:      post,
			MaxBodyBytes: authBody,
			Auth:         true,
			CSRF:         true,
			Limiter:      limitSSO,
		},
		{
			Path:         APIVersionPrefix + "/auth/step-up/sso/claim",
			Handler:      s.handleStepUpSSOClaim,
			Methods:      post,
			MaxBodyBytes: authBody,
			Auth:         true,
			CSRF:         true,
			Limiter:      limitStepUpSSO,
		},
		{
			// Change your own password (users_password.go). The current
			// password is the proof and counts toward the account's lock.
			Path:         APIVersionPrefix + "/auth/password",
			Handler:      s.handleChangePassword,
			Methods:      post,
			MaxBodyBytes: authBody,
			Auth:         true,
			CSRF:         true,
		},
		{
			// Not behind the auth wrapper: an expired access cookie must not
			// stop logout from ending the session. The handler ends only a
			// session whose token it verifies.
			Path:         APIVersionPrefix + "/auth/logout",
			Handler:      s.handleLogout,
			Methods:      post,
			MaxBodyBytes: authBody,
		},
		{
			Path:         APIVersionPrefix + "/auth/refresh",
			Handler:      s.handleRefreshToken,
			Methods:      post,
			MaxBodyBytes: authBody,
		},
		{
			Path:         APIVersionPrefix + "/auth/csrf",
			Handler:      s.handleCSRFToken,
			Methods:      get,
			MaxBodyBytes: authBody,
			Auth:         true,
		},
		// Wave 3 (#85): MFA + WebAuthn endpoints.
		{
			Path:         APIVersionPrefix + "/auth/login/totp",
			Handler:      s.handleLoginTOTP,
			Methods:      post,
			MaxBodyBytes: authBody,
		},
		{
			// Every factor change asks for the password again
			// (requireStepUp). Setup only stages a secret for this session
			// (totp_enrolment.go); verify from the same session stores it.
			// An account single sign-on created can enrol neither factor
			// (requireOwnSignIn, sso_factors.go).
			Path:         APIVersionPrefix + "/auth/totp/setup",
			Handler:      s.requireOwnSignIn(s.requireStepUp(s.handleTOTPSetup)),
			Methods:      post,
			MaxBodyBytes: authBody,
			Auth:         true,
			CSRF:         true,
		},
		{
			Path:         APIVersionPrefix + "/auth/totp/verify",
			Handler:      s.requireOwnSignIn(s.handleTOTPVerify),
			Methods:      post,
			MaxBodyBytes: authBody,
			Auth:         true,
			CSRF:         true,
		},
		{
			Path:         APIVersionPrefix + "/auth/totp/disable",
			Handler:      s.requireStepUp(s.handleTOTPDisable),
			Methods:      post,
			MaxBodyBytes: authBody,
			Auth:         true,
			CSRF:         true,
		},
		{
			Path:         APIVersionPrefix + "/auth/mfa/status",
			Handler:      s.handleMFAStatus,
			Methods:      get,
			MaxBodyBytes: authBody,
			Auth:         true,
		},
		{
			Path:         APIVersionPrefix + "/auth/webauthn/register/begin",
			Handler:      s.requireOwnSignIn(s.requireStepUp(s.handleWebAuthnRegisterBegin)),
			Methods:      post,
			MaxBodyBytes: authBody,
			Auth:         true,
			CSRF:         true,
		},
		{
			Path:         APIVersionPrefix + "/auth/webauthn/register/finish",
			Handler:      s.requireOwnSignIn(s.handleWebAuthnRegisterFinish),
			Methods:      post,
			MaxBodyBytes: passkeyBody,
			Auth:         true,
			CSRF:         true,
		},
		// The caller's own passkeys (handlers_passkeys.go). Removal changes
		// how the account signs in, so it asks for the password again.
		{
			Path:    APIVersionPrefix + "/auth/webauthn/credentials",
			Handler: s.handlePasskeyList,
			Methods: get,
			Auth:    true,
		},
		{
			Path:         APIVersionPrefix + "/auth/webauthn/credentials/{id}/rename",
			Handler:      s.requireBrowser(s.handlePasskeyRename),
			Methods:      post,
			MaxBodyBytes: authBody,
			Auth:         true,
			CSRF:         true,
		},
		{
			Path:         APIVersionPrefix + "/auth/webauthn/credentials/{id}",
			Handler:      s.requireStepUp(s.handlePasskeyRemove),
			Methods:      del,
			MaxBodyBytes: authBody,
			Auth:         true,
			CSRF:         true,
		},
		{
			Path:         APIVersionPrefix + "/auth/webauthn/login/begin",
			Handler:      s.handleWebAuthnLoginBegin,
			Methods:      post,
			MaxBodyBytes: authBody,
		},
		{
			Path:         APIVersionPrefix + "/auth/webauthn/login/finish",
			Handler:      s.handleWebAuthnLoginFinish,
			Methods:      post,
			MaxBodyBytes: passkeyBody,
		},
		{Path: APIVersionPrefix + "/status", Handler: s.handleStatus, Methods: get, Auth: true},
		{
			Path:         APIVersionPrefix + "/settings",
			Handler:      s.handleSettings,
			Methods:      getPut,
			Scope:        op,
			MaxBodyBytes: cfgBody,
			Auth:         true,
			CSRF:         true,
		},
		{
			Path:         APIVersionPrefix + "/settings/defaults",
			Handler:      s.handleSettingsDefaults,
			Methods:      get,
			Scope:        op,
			MaxBodyBytes: cfgBody,
			Auth:         true,
		},
		{
			Path:         APIVersionPrefix + "/settings/cable",
			Handler:      s.handleCableTestSettings,
			Methods:      getPut,
			Scope:        op,
			MaxBodyBytes: cfgBody,
			Auth:         true,
			CSRF:         true,
		},
		{Path: APIVersionPrefix + "/interfaces", Handler: s.handleInterfaces, Methods: get, Auth: true},
		{
			Path:    APIVersionPrefix + "/interfaces/monitored",
			Handler: s.handleMonitoredInterfaces,
			Methods: getPut,
			Scope:   op, // PUT saves the list in the settings file
			Auth:    true,
			CSRF:    true,
		},
		{
			// Approving an interface lets Seed send and capture on it, so it
			// takes an administrator at the keyboard (ADR 0036, D-SEED-128).
			Path:    APIVersionPrefix + "/interfaces/approvals",
			Handler: s.requireStepUp(s.handleInterfaceApproval),
			Methods: post,
			Scope:   roles.Admin,
			Limiter: limitEndpoint,
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    APIVersionPrefix + "/interface",
			Handler: s.handleInterface,
			Methods: getPut,
			Scope:   op, // PUT saves the choice in the settings file (writeGated: operator+)
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    APIVersionPrefix + "/network/mtu",
			Handler: s.requireStepUp(s.handleSetMTU),
			Methods: post,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		{
			// Restarting ends Seed's run; the step-up and admin scope keep it to
			// an administrator at the keyboard (ADR 0036).
			Path:    APIVersionPrefix + "/service/restart",
			Handler: s.requireStepUp(s.handleServiceRestart),
			Methods: post,
			Scope:   roles.Admin,
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:         APIVersionPrefix + "/config/backups",
			Handler:      s.handleConfigBackups,
			Methods:      get,
			MaxBodyBytes: cfgBody,
			Auth:         true,
		},
		{
			Path:         APIVersionPrefix + "/config/backup",
			Handler:      s.handleConfigBackupCreate,
			Methods:      post,
			Scope:        op,
			MaxBodyBytes: cfgBody,
			Auth:         true,
			CSRF:         true,
		},
		{
			Path:         APIVersionPrefix + "/config/backup/delete",
			Handler:      s.handleConfigBackupDelete,
			Methods:      del,
			Scope:        op,
			MaxBodyBytes: cfgBody,
			Auth:         true,
			CSRF:         true,
		},
		{
			// A backup holds the sign-on providers and their role maps, so a
			// restore takes what saving those takes.
			Path:         APIVersionPrefix + "/config/restore",
			Handler:      s.requireStepUp(s.handleConfigRestore),
			Methods:      post,
			Scope:        roles.Admin,
			MaxBodyBytes: cfgBody,
			Auth:         true,
			CSRF:         true,
		},
		{
			Path:         APIVersionPrefix + "/config/version",
			Handler:      s.handleConfigVersion,
			Methods:      get,
			MaxBodyBytes: cfgBody,
			Auth:         true,
		},
		{
			// The collection: list and create. PUT and DELETE need an id, so they
			// live on the /profiles/{profileId} route below; declaring them here only ever
			// produced a 405 from the handler (#3261).
			Path:    APIVersionPrefix + "/profiles",
			Handler: s.handleProfiles,
			Methods: getPost,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		{
			// Read only: the UI switches profiles through /profiles/switch,
			// and the POST and PUT aliases that once lived here were a second
			// and third way to make the same change.
			Path:    APIVersionPrefix + "/profiles/active",
			Handler: s.handleActiveProfile,
			Methods: get,
			Auth:    true,
		},
		{
			Path:    APIVersionPrefix + "/profiles/import",
			Handler: s.handleImportProfiles,
			Methods: post,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    APIVersionPrefix + "/profiles/export",
			Handler: s.handleExportProfiles,
			Methods: get,
			Auth:    true,
		},
		{
			// The UI switches profiles by posting {profileId} here. Registered
			// as its own route rather than handled inside the prefix route
			// because a route the registry can see is a route the capability
			// manifest and the route-consumer gate can see.
			Path:    APIVersionPrefix + "/profiles/switch",
			Handler: s.handleSetActiveProfile,
			Methods: post,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		{
			// One pattern per shape, so the mux hands each handler its id
			// (r.PathValue) and the OpenAPI document names every path. A
			// single "/profiles/" prefix route parsed the id out of the URL by
			// hand, and the duplicate handler trimmed a stale unversioned
			// prefix: every duplicate looked up "/api/v1/profiles/<id>".
			Path:    APIVersionPrefix + "/profiles/{profileId}",
			Handler: s.handleProfile,
			Methods: getPutDel,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    APIVersionPrefix + "/profiles/{profileId}/settings",
			Handler: s.handleUpdateProfileSettings,
			Methods: []string{http.MethodPatch},
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    APIVersionPrefix + "/profiles/{profileId}/duplicate",
			Handler: s.handleDuplicateProfile,
			Methods: post,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		{Path: APIVersionPrefix + "/setup/status", Handler: s.handleSetupStatus, Methods: get},
		{Path: APIVersionPrefix + "/setup/complete", Handler: s.handleSetupComplete, Methods: post},
		{
			Path:    APIVersionPrefix + "/recovery/status",
			Handler: s.handleRecoveryStatus,
			Methods: get,
		},
		{
			Path:    APIVersionPrefix + "/recovery/complete",
			Handler: s.handleRecoveryComplete,
			Methods: post,
		},
		// Passkey recovery is "Forgot password" for an account with a
		// passkey. Like login it runs before any session exists, so it
		// carries no CSRF token; each step takes the login rate limiter.
		{
			Path:         APIVersionPrefix + "/recovery/passkey/begin",
			Handler:      s.handlePasskeyRecoveryBegin,
			Methods:      post,
			MaxBodyBytes: authBody,
		},
		{
			Path:         APIVersionPrefix + "/recovery/passkey/finish",
			Handler:      s.handlePasskeyRecoveryFinish,
			Methods:      post,
			MaxBodyBytes: passkeyBody,
		},
		{
			Path:         APIVersionPrefix + "/recovery/passkey/complete",
			Handler:      s.handlePasskeyRecoveryComplete,
			Methods:      post,
			MaxBodyBytes: authBody,
		},
		// Single sign-on (msn-owner-decisions §33). The handshake is public by
		// nature. Starting one takes the per-client sign-on limiter, which
		// bounds how many pkg/oidc ceremonies one client can hold open; login
		// and callback both honour the password form's lockout, and a refused
		// callback is charged to it. Settings are admin-only (handler-enforced
		// for GET) and Pro, and a write needs a step-up: the group-to-role map
		// decides who becomes an administrator (D-SEED-167).
		{Path: APIVersionPrefix + "/sso/providers", Handler: s.handleSSOProviders, Methods: get},
		{Path: APIVersionPrefix + "/sso/login", Handler: s.handleSSOLogin, Methods: get, Limiter: limitSSO},
		{Path: APIVersionPrefix + "/sso/callback", Handler: s.handleSSOCallback, Methods: get},
		{
			Path:    APIVersionPrefix + "/sso/settings",
			Handler: s.requireStepUp(s.handleSSOSettings),
			Methods: getPut,
			Scope:   roles.Admin,
			Feature: featureSSO,
			Auth:    true,
			CSRF:    true,
		},
		{Path: APIVersionPrefix + "/health", Handler: s.handleHealth, Methods: get, Auth: true},
	})
}

// setupPathRoutes registers path-analysis routes.
// Both endpoints are gated on the `path_analysis` feature (Pro tier);
// Free / Starter receive 422 with an upgrade hint. They probe a host that the
// caller names, so both take the operator role and are rate-limited.
func (s *Server) setupPathRoutes() {
	post := []string{http.MethodPost}
	s.routes.RegisterAll([]route.Route{
		{
			Path:    APIVersionPrefix + "/path/traceroute",
			Handler: s.handleTraceroute,
			Methods: post,
			Scope:   roles.Operator,
			Feature: "path_analysis",
			Limiter: limitEndpoint,
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    APIVersionPrefix + "/path/path",
			Handler: s.handlePath,
			Methods: post,
			Scope:   roles.Operator,
			Feature: "path_analysis",
			Limiter: limitEndpoint,
			Auth:    true,
			CSRF:    true,
		},
	})
}

// setupSSEAndStatic registers SSE and static file handlers.
func (s *Server) setupSSEAndStatic() {
	// SSE endpoint for real-time updates. Gated on `live_telemetry`
	// (Pro tier) per FEATURE_TIER_MATRIX — the live stream of card
	// data (RSSI, link state, gateway latency, etc.) is the Pro-tier
	// real-time surface. Free / Starter get card data via the
	// per-endpoint REST handlers without the WebSocket-like stream.
	// `/discovery/engine/events` (the discovery-lifecycle SSE) is
	// intentionally NOT gated here — discovery is a Free-tier surface.
	s.routes.Register(route.Route{
		Path:    APIVersionPrefix + "/events",
		Handler: s.handleSSE,
		Methods: []string{http.MethodGet},
		Feature: "live_telemetry",
		Auth:    true,
	})
	var ui http.Handler
	frontendFS, err := getUIFS()
	if err != nil {
		logging.GetLogger().
			Warn("Failed to get embedded frontend FS, falling back to disk", "error", err)
		ui = http.FileServer(http.Dir("internal/api/ui"))
	} else {
		logging.GetLogger().Info("Serving frontend from embedded filesystem", "embedded", isUIEmbedded())
		ui = spaHandler(http.FS(frontendFS))
	}
	// Catch-alls, hidden from the API document. An unknown /api path still
	// meets Auth and CSRF before its 404, so an unauthenticated caller cannot
	// tell a route that exists from one that does not.
	s.routes.RegisterAll([]route.Route{
		{Path: "/api/", Handler: ui.ServeHTTP, Auth: true, CSRF: true, Hidden: true},
		{Path: "/", Handler: ui.ServeHTTP, Hidden: true},
	})
}
