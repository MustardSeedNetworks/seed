package api

// server_init.go contains the per-subsystem initialisation helpers that
// NewServer composes: DNS/discovery, target networks, database +
// migration, the database-dependent engines, MIB DB, SSE + log broadcaster,
// discovery pipeline, vulnerability scanner, CORS origin policy, the
// retention engine, and the health and settings use-cases.

import (
	"context"
	"log/slog"

	alertdelivery "github.com/MustardSeedNetworks/seed/internal/alerts/delivery"
	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/config"
	dhcpanomaly "github.com/MustardSeedNetworks/seed/internal/dhcp/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/dns"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/export"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/gateway"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	discoveryanomaly "github.com/MustardSeedNetworks/seed/internal/discovery/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/discovery/enumerate"
	"github.com/MustardSeedNetworks/seed/internal/discovery/fingerprint"
	"github.com/MustardSeedNetworks/seed/internal/discovery/resolve"
	"github.com/MustardSeedNetworks/seed/internal/discovery/vuln"
	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/platform/events"
	"github.com/MustardSeedNetworks/seed/internal/platform/jobs"
	"github.com/MustardSeedNetworks/seed/internal/platform/outbox"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/retention"
	"github.com/MustardSeedNetworks/seed/internal/topology"
)

// initNetworkServices initializes DNS servers and device discovery subnets.
func (s *Server) initNetworkServices(cfg *config.Config) {
	// Initialize DNS tester with configured servers from config
	if len(cfg.DNS.Servers) > 0 {
		configuredServers := make([]dns.ConfiguredServer, 0, len(cfg.DNS.Servers))
		for _, d := range cfg.DNS.Servers {
			configuredServers = append(configuredServers, dns.ConfiguredServer{
				Address: d.Address,
				Enabled: d.Enabled,
			})
		}
		s.dnsTester().SetConfiguredServers(configuredServers)
	}
	s.dnsTester().SetConfiguredServerLimit(s.dnsServerLimit)

	// Initialize device discovery with configured target networks
	s.initTargetNetworks(cfg)
}

// initTargetNetworks configures device discovery with target networks from config.
func (s *Server) initTargetNetworks(cfg *config.Config) {
	if len(cfg.NetworkDiscovery.TargetNetworks) == 0 {
		return
	}

	enabledCIDRs := s.collectEnabledSubnets(cfg)
	if len(enabledCIDRs) == 0 {
		return
	}

	if err := s.deviceDiscovery().SetTargetNetworks(enabledCIDRs); err != nil {
		logging.GetLogger().Warn("Failed to set target networks", "error", err)
		return
	}

	logging.GetLogger().Info("Configured target networks for scanning", "count", len(enabledCIDRs))
}

// collectEnabledSubnets extracts enabled subnet CIDRs from configuration.
func (s *Server) collectEnabledSubnets(cfg *config.Config) []string {
	enabledCIDRs := make([]string, 0, len(cfg.NetworkDiscovery.TargetNetworks))
	for _, subnet := range cfg.NetworkDiscovery.TargetNetworks {
		if subnet.Enabled {
			enabledCIDRs = append(enabledCIDRs, subnet.CIDR)
		}
	}
	return enabledCIDRs
}

// initDatabaseServices configures database-backed services if a database is
// wired.
func (s *Server) initDatabaseServices(cfg *config.Config) {
	if s.persist == nil {
		return
	}

	// Set up database-backed user store for authentication
	userStore := app.NewAuthUserStore(s.persist)
	s.authManager().SetUserStore(userStore)
	s.persist.OnSessionsEnded(s.sessions.RevokeAccount)

	// No user may keep the old default password as a live credential. One
	// Argon2 per user, once, here; never on a request path.
	if retired, err := app.RetireLegacyDefaultPasswords(context.Background(), s.persist); err != nil {
		logging.GetLogger().Error("Failed to check stored passwords for the old default", "error", err)
	} else if len(retired) > 0 {
		logging.GetLogger().Warn("Users still had the old default password; it no longer works. "+
			"Reset them through setup or password recovery",
			"users", retired, "event", "auth.password.legacy_default_retired")
	}

	s.restoreBootstrapAdmin(context.Background(), cfg, userStore)

	// Initialize MIB database for SNMP OID resolution
	s.initMibDatabase()

	// Start the background maintenance loop (fixes #848). s.persist is non-nil here
	// (the function returns early otherwise), so it always runs: it sweeps jobs
	// retention every tick (the runner map + jobs table always grow) and applies
	// the data-retention policy when a positive window is configured.
	s.retentionStopCh = make(chan struct{})
	go s.startMaintenance(cfg.Database.RetentionDays)
}

// initDatabaseDependentServices wires every service that needs a
// live database connection. Called from NewServer after s.persist
// is populated. Splits into per-concern helpers to keep each scope
// focused and to keep NewServer under the funlen limit.
func (s *Server) initDatabaseDependentServices() {
	db := s.persist
	if db == nil {
		// Tests construct a Server without a DB; skip the
		// database-dependent wiring entirely rather than crash.
		return
	}
	engines := app.NewEnginePersistence(db)
	s.initLicense()
	s.initAnomalyPlatform(engines.Anomalies)
	s.initProbeEngine(engines.Probes)
	s.initRetentionEngine(engines.Rollups)
	s.initTelemetry(engines.Telemetry)
	s.initListeners(app.NewListenerPersistence(db))
	s.initTopologyReconcilers(engines.Topology)
	s.initAlertPipelines(engines.ListenerAlerts, engines.ObservationAlerts)
	s.initSNMPPoller(engines.SNMPPoller)
}

// initMibDatabase initializes the MIB database and loads built-in OID definitions.
func (s *Server) initMibDatabase() {
	mibDB := app.NewMIBDatabase(s.persist)
	s.mibDB = mibDB

	// Load built-in OID definitions (918+ standard OIDs from RFC MIBs)
	if err := mibDB.LoadBuiltinOIDs(); err != nil {
		logging.GetLogger().Error("Failed to load built-in MIB OIDs", "error", err)
		return
	}

	// Log statistics
	stats, err := mibDB.Stats()
	if err != nil {
		logging.GetLogger().Warn("Failed to get MIB database stats", "error", err)
		return
	}
	logging.GetLogger().Info("MIB database initialized",
		"oid_entries", stats["oid_entries"],
		"mib_count", stats["mib_count"])
}

// initSSEAndLogging initializes the SSE hub and log broadcaster.
func (s *Server) initSSEAndLogging() {
	db := s.persist
	// Initialize SSE hub for real-time updates
	s.sse = NewSSEHub()
	go s.sseHub().Run()

	// Initialize log broadcaster for real-time log streaming
	s.logBroadcast = logging.InitBroadcaster(logBroadcasterBufferSize)

	// Initialize the in-process event bus and the unified job runner (ADR-0004 /
	// ADR-0005). The runner publishes job state changes onto the bus; the
	// /api/v1/jobs surface (POST/GET/DELETE + the /jobs/events SSE stream)
	// adapts it. Both Close() on shutdown. The job kinds are registered by
	// NewServer once the use-cases they run on are wired.
	s.bus = events.New(logging.GetLogger())
	jobsCfg := jobs.Config{Retention: jobsRetention, Hold: s.updates.runs.hold}
	var jobStore *app.JobStore
	if db != nil {
		// Durable backing (Phase 5c): the runner write-throughs lifecycle
		// transitions so a job survives a restart. Without a database the runner
		// stays in-memory only (the fail-cleanly v1).
		jobStore = app.NewJobStore(db)
		jobsCfg.Store = jobStore
	}
	s.jobRunner = jobs.New(
		s.bus, logging.GetLogger(), jobsCfg,
	)
	if jobStore != nil {
		// Durable Idempotency-Key dedup (Phase 5c-4): survives restart, so a
		// client retry across a restart still replays rather than duplicating.
		s.jobIdemp = newDBJobIdempotency(jobStore, logging.GetLogger())
	} else {
		s.jobIdemp = newJobIdempotencyCache(jobIdempotencyCapacity)
	}

	// Reconcile jobs left in-flight by a previous process: their handler
	// goroutines died with that process, so they can never complete and are
	// transitioned to failed. No-op when the runner has no durable store.
	if db != nil {
		if n, recErr := s.jobsRunner().Recover(context.Background()); recErr != nil {
			logging.GetLogger().Warn("job recovery failed", "error", recErr)
		} else if n > 0 {
			logging.GetLogger().Info("recovered interrupted jobs from a prior run", "count", n)
		}
	}

	// Transactional-outbox relay (ADR-0017): drains durable events written in a
	// domain transaction and republishes them post-commit onto the same bus. It
	// needs both the bus (built just above) and a durable store, so it is created
	// here and attached to the background components — started/stopped with them.
	// Dormant until a producer enqueues (no producer is rewired today; the jobs
	// runner keeps publishing directly). Subscribers register before Start, so a
	// future durable consumer never misses the startup replay.
	if db != nil && s.background != nil {
		s.background.Outbox = outbox.NewRelay(
			app.NewOutboxStore(db), s.eventBus(), logging.GetLogger(),
		)
	}

	// Monitor-mode capture starts with the background components, so one on an
	// interface no administrator approved is dropped here, with a WARN.
	if s.background != nil && s.background.WiFiCapture != nil &&
		!s.backgroundInterfaceApproved("wifi-capture", s.background.WiFiCapture.Interface(), actionWiFi) {
		s.background.WiFiCapture = nil
	}

	// The cmd layer built the report scheduler before the server owned the
	// licence manager and the device groups; give it the check the schedule
	// routes use (#3050) and the group read a scoped schedule runs through.
	// Both are read per run, so a later activation or membership edit applies.
	if s.background != nil && s.background.Reporting != nil {
		sched := s.background.Reporting.Scheduler()
		sched.SetEntitlement(func() bool {
			return s.hasFeature("scheduled_reports")
		})
		sched.SetGroupResolver(s.resolveReportGroup)
	}

	// Wire up database persistence for logs if database is available
	if db != nil {
		s.logBroadcaster().SetDBWriter(app.NewLogWriter(db))
		logging.GetLogger().
			Info("Log broadcaster initialized with database persistence", "buffer_size", logBroadcasterBufferSize)
	} else {
		logging.GetLogger().Info(
			"Log broadcaster initialized (memory-only, no database)",
			"buffer_size",
			logBroadcasterBufferSize,
		)
	}

	// Wire up database persistence for devices if database is available
	if db != nil {
		s.deviceDiscovery().SetDBWriter(app.NewDeviceWriter(db))
		logging.GetLogger().Info("Device discovery initialized with database persistence")
	}
}

// initDiscovery initializes the shared discovery profiler, port scanner, and
// the discovery service. (The legacy pipeline orchestrator was retired in
// Phase 7 — discovery now runs through the engine + jobs spine.)
func (s *Server) initDiscovery(cfg *config.Config) {
	// Create SHARED DeviceProfiler - used by Service and Engine
	// This ensures port scan results and SNMP data are consistent across the system
	sharedProfiler := discovery.NewDeviceProfiler(discovery.DefaultProfilerConfig(), s.snmpCreds)
	s.profiler = sharedProfiler

	// Create PortScanner for Engine
	portScanner, err := fingerprint.NewPortScanner(portScannerTimeout)
	if err != nil {
		logging.GetLogger().Warn("Failed to create port scanner", "error", err)
	} else {
		s.portScanner = portScanner
	}

	// The service sweeps s.deviceDisc, the registry the API lists and the
	// discovery settings feed, never one of its own (seed#2831).
	if s.deviceDisc != nil {
		s.deviceDisc.SetSNMPCredentials(s.snmpCreds)
		s.deviceDisc.SetScanGate(s.discoveryScanGate())
	}
	s.discoverySvc = enumerate.NewService(cfg, s.deviceDisc, sharedProfiler)
	logging.GetLogger().Info("Discovery service initialized with shared profiler")
}

// initWiredAnomalies creates the problem detector and points it and the rogue
// DHCP detector at the shared anomaly Coordinator: a duplicate IP address or
// a bad subnet mask opens one anomaly per address, an SNMPv3 device that
// answers a community one per device, and rogue DHCP servers one per capture
// interface, each resolved when the condition ends. The anomaly alert bridge
// raises their alerts. Without the anomaly platform the detectors still run
// and only the anomalies are missing.
func (s *Server) initWiredAnomalies() {
	s.problemDet = discovery.NewProblemDetector()
	if s.deviceDisc != nil {
		s.problemDet.SetConflictSource(s.deviceDisc.IPConflicts)
	}
	s.problemDet.SetGatewaySource(hostGateway)
	if s.anomalyCoord == nil {
		return
	}
	logger := logging.GetLogger()
	wired, err := discoveryanomaly.New(s.anomalyCoord, logger)
	if err != nil {
		logger.Warn("wired anomaly producer init failed", "error", err)
	} else {
		s.problemDet.AddListener(wired)
		s.wiredProducer = wired
	}
	s.initDeviceAuthorizations(logger)
	if s.rogueDet == nil {
		return
	}
	rogues, err := dhcpanomaly.New(s.anomalyCoord, func() string { return s.rogueDet.GetConfig().Interface }, logger)
	if err != nil {
		logger.Warn("rogue DHCP anomaly producer init failed", "error", err)
		return
	}
	s.rogueDet.SetListener(rogues)
	s.rogueDet.Restore(rogues.Restore())
}

// initDeviceAuthorizations builds the service that keeps the class operators
// give discovered devices and raises the unauthorized and flagged ones.
func (s *Server) initDeviceAuthorizations(logger *slog.Logger) {
	if s.persist == nil || s.deviceDisc == nil {
		return
	}
	auths, err := discoveryanomaly.NewAuthorizations(
		s.anomalyCoord, app.NewAuthorizationStore(s.persist), s.deviceDisc.GetDevice, logger)
	if err != nil {
		logger.Warn("device authorization init failed", "error", err)
		return
	}
	s.deviceAuth = auths
}

// initVulnerabilityScanner initializes the vulnerability scanner if enabled.
func (s *Server) initVulnerabilityScanner(cfg *config.Config) {
	if !cfg.Security.VulnerabilityScanning.Enabled {
		return
	}

	scannerCfg := &vuln.VulnerabilityScannerConfig{
		Enabled:           cfg.Security.VulnerabilityScanning.Enabled,
		CVEDatabase:       cfg.Security.VulnerabilityScanning.CVEDatabase,
		NVDAPIKey:         cfg.Security.VulnerabilityScanning.NVDAPIKey,
		UpdateInterval:    cfg.Security.VulnerabilityScanning.UpdateInterval,
		SeverityThreshold: cfg.Security.VulnerabilityScanning.SeverityThreshold,
		MaxConcurrent:     cfg.Security.VulnerabilityScanning.MaxConcurrent,
	}

	vulnScanner, err := vuln.NewVulnerabilityScanner(scannerCfg)
	if err != nil {
		logging.GetLogger().Warn("Failed to initialize vulnerability scanner", "error", err)
		return
	}
	if s.persist != nil {
		vulnScanner.SetStore(app.NewVulnStore(s.persist))
	}
	s.vulnScan = vulnScanner
	logging.GetLogger().Info("Vulnerability scanner initialized",
		"cve_database", scannerCfg.CVEDatabase, "threshold", scannerCfg.SeverityThreshold)

	// Initialize Bluetooth scanner
	btConfig := enumerate.DefaultBluetoothScanConfig()
	var ouiDB *resolve.OUIDatabase
	if s.deviceDisc != nil {
		ouiDB = s.deviceDisc.GetOUIDatabase()
	}
	s.bluetoothScan = enumerate.NewBluetoothScanner("", btConfig, ouiDB)
	if s.persist != nil {
		s.bluetoothScan.SetStore(app.NewBluetoothStore(s.persist))
	}
	s.attachBLEHelper()
	logging.GetLogger().Info("Bluetooth scanner initialized")

	// Initialize WiFi bridge connecting wifi to discovery
	if s.wifiScan != nil {
		wifiBridgeConfig := enumerate.DefaultWiFiBridgeConfig()
		s.wifiBridgeSvc = enumerate.NewWiFiBridge(
			s.wifiScan,
			s.wifiMgr,
			ouiDB,
			wifiBridgeConfig,
		)
		logging.GetLogger().Info("WiFi bridge initialized")
	}

	// Initialize Discovery Engine (primary unified discovery system)
	engineConfig := discovery.DefaultEngineConfig()
	s.discoveryEng = discovery.NewEngine(engineConfig)

	// Wire in all collectors
	if s.deviceDisc != nil {
		s.discoveryEng.SetWiredCollector(s.deviceDisc)
	}
	if s.wifiBridgeSvc != nil {
		s.discoveryEng.SetWiFiCollector(s.wifiBridgeSvc)
	}
	if s.bluetoothScan != nil {
		s.discoveryEng.SetBluetoothCollector(s.bluetoothScan)
	}
	if s.profiler != nil {
		s.discoveryEng.SetProfiler(s.profiler)
	}
	if s.portScanner != nil {
		s.discoveryEng.SetPortScanner(s.portScanner)
	}
	if s.vulnScan != nil {
		// ADR-0018: the vuln assessment stage is a subpackage adapter injected
		// as the engine's Assessor port, built over the engine's registry + bus.
		s.discoveryEng.SetAssessor(vuln.NewStage(
			s.vulnScan,
			s.discoveryEng.Registry(),
			s.discoveryEng.EventBus(),
		))
	}

	// Start the engine
	if startErr := s.discoveryEng.Start(context.Background()); startErr != nil {
		logging.GetLogger().Error("Failed to start discovery engine", "error", startErr)
	} else {
		logging.GetLogger().Info("Discovery engine started",
			"capabilities", s.discoveryEng.GetCapabilities(),
		)
	}
}

// newDiscoverySNMPCredentials builds discovery's vault-backed credential
// source (#2118). It returns nil — and discovery then probes no SNMP at all —
// when there is no database or no keyring to decrypt with, because the only
// other way to answer an SNMP probe would be the plaintext file-config
// communities #1799 removed.
func (s *Server) newDiscoverySNMPCredentials(cfg *config.Config) discovery.SNMPCredentialProvider {
	if cfg == nil || s.persist == nil {
		logging.GetLogger().Warn("SNMP discovery disabled: no credential vault available")
		return nil
	}
	keyring, err := cfg.CredentialKeyring()
	if err != nil {
		logging.GetLogger().Warn("SNMP discovery disabled: no credential keyring", "error", err)
		return nil
	}
	creds, err := app.NewDiscoverySNMPCredentials(s.persist, keyring, &cfg.SNMP)
	if err != nil {
		logging.GetLogger().Warn("SNMP discovery disabled", "error", err)
		return nil
	}
	return creds
}

// initRetentionEngine constructs the unified retention engine and
// registers its rollup sources. The engine is
// tier-aware — it reads license.Manager on each pass — so in-place
// license upgrades take effect on the next tick.
//
// V1.0 NMS expansion — Stage A2.
func (s *Server) initRetentionEngine(sources []retention.RollupSource) {
	retentionEngine := retention.New(
		licenseTierAdapter{lm: s.licenseMgr},
		logging.GetLogger(),
	)
	for _, src := range sources {
		retentionEngine.Register(src)
	}
	s.retentionEngine = retentionEngine
	if regErr := s.registerEngineIfLicensed(retentionEngine); regErr != nil {
		logging.GetLogger().Warn("retention engine registry registration failed", "error", regErr)
	}
}

// licenseTierAdapter satisfies retention.TierProvider with the tier the
// license manager grants now. nil-safe — falls back to TierFree when no
// license manager is wired.
type licenseTierAdapter struct {
	lm *license.Manager
}

// GetTier returns the granted tier, Free when there is no manager or no live
// grant.
func (a licenseTierAdapter) GetTier() license.Tier {
	if a.lm == nil {
		return license.TierFree
	}
	return license.EffectiveTier(a.lm)
}

// initHealthUseCases wires the health-monitoring use-case (ADR-0020) from the
// composition root over the server's lazy accessor for the database, whose
// unified anomaly store is the only remaining concern after the dead
// health_check_results read-path was deleted (ADR-0026), so a nil or later-set
// database (the test harness) is honored.
func (s *Server) initHealthUseCases() {
	s.healthMonitoring = app.NewHealthMonitoring(s.persistence, s.anomalyEngine)
	s.snmpAnomalies = app.NewSourceAnomalies(anomaly.SourceSNMP, s.persistence, s.anomalyEngine)
	s.wiredAnomalies = app.NewSourceAnomalies(anomaly.SourceWired, s.persistence, s.anomalyEngine)
	s.healthSettings = app.NewHealthSettings(
		s.persistence, s.rescheduleProbeEngine,
		s.config, s.configPath, s.dnsTester, s.speedtestTester,
	)
}

// initDiscoveryUseCases wires the discovery use-cases (ADR-0020) from the
// composition root: the unified-discovery engine, the network problem detector,
// and the Bluetooth scanner, each over the server's lazy accessors so a nil or
// later-set collaborator (the test harness) is honored. The problem detector's
// scan reads the discovered devices through the device-discovery accessor.
func (s *Server) initDiscoveryUseCases() {
	s.discoveryDevices = app.NewDiscoveryDevices(s.discoveryEngine)
	s.discoverySettings = app.NewDiscoverySettings(
		s.config, s.configPath, s.deviceDiscovery, s.discoveryService,
	)
	s.networkProblems = app.NewProblems(s.problemDetector, s.discoveryService)
	s.topologyQueries = app.NewTopologyQueries(s.persistence, topologyMaxLimit)
	s.exportService = export.NewService(serverExportSources{s: s})
	s.logQuery = app.NewLogQuery(s.persistence)
	s.historyQueries = app.NewHistory(s.persistence)
	s.vulnTriage = app.NewVulnTriage(s.persistence)
	s.flows = app.NewFlows(s.persistence)
	s.lifecycleEoX = app.NewLifecycleStore(s.persistence)
	s.initLifecycleFeed()
	s.initIntegrations()
	s.interfaceStats = app.NewInterfaceStats(s.persistence)
	s.ipSLA = app.NewIPSLA(s.persistence)
	s.pollingTargets = app.NewPollingTargets(s.persistence, s.pollingTargetLimit)
	s.deviceGroups = app.NewDeviceGroups(s.persistence)
	s.autotestResults = app.NewAutotestResults(s.persistence)
	if images, err := app.NewDeviceConfigImages(s.persistence); err == nil {
		s.deviceImages = images
	}
	s.initVaultUseCases()
	s.alertInbox = app.NewAlertInbox(s.persistence)
	s.scrape = app.NewScrape(s.persistence)
}

// initSettingsUseCases wires the ADR-0020 settings, profiles, network-IP, and
// alert-rule use-cases. The composition root builds the adapters; api passes
// its lazy db/manager accessors + live config. Split out of NewServer to
// keep it under the funlen limit.
func (s *Server) initSettingsUseCases() {
	s.settingsStore = app.NewSettings(s.persistence, s.config)
	s.settingsManagement = app.NewSettingsManagement(s.config, s.configPath,
		func() *alertdelivery.Manager { return s.alertDelivery })
	s.configBackups = app.NewConfigBackups(s.config, s.configPath,
		func() *alertdelivery.Manager { return s.alertDelivery })
	s.securitySettings = app.NewSecuritySettings(s.config, s.configPath, s.rogueDetector)
	s.profiles = app.NewProfiles(s.persistence, s.config, s.configPath)
	s.networkIP = app.NewNetworkIP(s.netManager, s.config, s.configPath)
	s.alertRules = app.NewAlertRules(s.persistence)
}

// initTopologyReconcilers wires the four Stage A4 reconcilers
// (sysinfo, iftable, edge, arp) into the engine registry. They
// consume snmp_observations on a tick and maintain the fat-Node
// topology graph in topology_nodes / topology_interfaces /
// topology_links / topology_arp_bindings.
//
// V1.0 NMS expansion — Stage A4 wire-up.
func (s *Server) initTopologyReconcilers(cfg app.TopologyReconcilers) {
	logger := logging.GetLogger()
	cfg.SysInfo.Logger = logger
	cfg.IfTable.Logger = logger
	cfg.Edge.Logger = logger
	cfg.ARP.Logger = logger

	if r, err := topology.NewSysInfoReconciler(cfg.SysInfo); err != nil {
		logger.Warn("sysinfo reconciler init failed", "error", err)
	} else if regErr := s.registerEngineIfLicensed(r); regErr != nil {
		logger.Warn("sysinfo reconciler registry registration failed", "error", regErr)
	}

	if r, err := topology.NewIfTableReconciler(cfg.IfTable); err != nil {
		logger.Warn("iftable reconciler init failed", "error", err)
	} else if regErr := s.registerEngineIfLicensed(r); regErr != nil {
		logger.Warn("iftable reconciler registry registration failed", "error", regErr)
	}

	if r, err := topology.NewEdgeReconciler(cfg.Edge); err != nil {
		logger.Warn("edge reconciler init failed", "error", err)
	} else if regErr := s.registerEngineIfLicensed(r); regErr != nil {
		logger.Warn("edge reconciler registry registration failed", "error", regErr)
	}

	if r, err := topology.NewARPReconciler(cfg.ARP); err != nil {
		logger.Warn("arp reconciler init failed", "error", err)
	} else if regErr := s.registerEngineIfLicensed(r); regErr != nil {
		logger.Warn("arp reconciler registry registration failed", "error", regErr)
	}
}

// restoreBootstrapAdmin rebuilds the admin from the config's copy (setup
// writes both, and headless setup with no database file yet writes only the
// config) when the users table has no admin: a new or lost database. It never
// recreates an admin that another admin deleted; recovery is the way back
// for an operator locked out of every admin.
func (s *Server) restoreBootstrapAdmin(ctx context.Context, cfg *config.Config, userStore app.AuthUserStore) {
	if auth.IsDefaultPasswordHash(cfg.Auth.DefaultPasswordHash) {
		return
	}
	created, err := userStore.RestoreBootstrapAdmin(ctx, cfg.Auth.DefaultUsername, cfg.Auth.DefaultPasswordHash)
	switch {
	case err != nil:
		logging.GetLogger().ErrorContext(ctx, "Failed to restore the admin from config", "error", err,
			"username", cfg.Auth.DefaultUsername)
	case created:
		logging.GetLogger().InfoContext(ctx, "Admin restored from config into an empty users table",
			"username", cfg.Auth.DefaultUsername)
	}
}

// hostGateway is the seed host's IPv4 default gateway, or "" when it has
// none or the routing table cannot be read: the bad-mask check then decides
// a network's mask from its routers and neighbours alone.
func hostGateway() string {
	gw, err := gateway.DetectGateway()
	if err != nil {
		return ""
	}
	return gw
}
