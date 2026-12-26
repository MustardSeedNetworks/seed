package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/roots/pkg/apierr/classify"
	"github.com/MustardSeedNetworks/roots/pkg/hostservice"
	"github.com/MustardSeedNetworks/roots/pkg/instance"
	"github.com/MustardSeedNetworks/roots/pkg/ratelimit"
	"github.com/MustardSeedNetworks/roots/pkg/reexec"
	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/MustardSeedNetworks/roots/pkg/winservice"

	api "github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/discovery/enumerate"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/netif"
	"github.com/MustardSeedNetworks/seed/internal/paths"
	"github.com/MustardSeedNetworks/seed/internal/version"
	"github.com/MustardSeedNetworks/seed/internal/wifi/radio"
)

const (
	// logBroadcasterBufferSize is the number of log entries to buffer for streaming to the frontend.
	logBroadcasterBufferSize = 1000

	// signalChannelBufferSize is the buffer size for the OS signal channel to handle SIGINT/SIGTERM.
	signalChannelBufferSize = 2

	// shutdownTimeoutSeconds is how long a stop may take before Seed exits
	// anyway. launchd kills a daemon after 20 seconds, and an uninstall or an
	// update waits for the stop.
	shutdownTimeoutSeconds = 6
)

func initServeCmd(state *cliState) {
	serveCmd := &cobra.Command{
		Use:   "serve",
		Short: "Start Seed server",
		Long: `Start Seed network diagnostics server.

The server provides a web-based UI for network diagnostics, monitoring,
and analysis. It serves HTTPS only on port 8443 — the daemon binds no
plain-HTTP listener, so clients must use the https:// scheme.`,
		Example: `  # Start with the default config
  seed serve

  # Start with a specific config file
  seed serve --config /etc/seed/seed.json

  # Start behind a trusted reverse proxy (CIDR list)
  seed serve --trusted-proxies 10.0.0.0/8,192.168.1.0/24

  # Keep the certificate and the data in directories of your own (test and demo runs)
  seed serve --cert-dir ./run/certs --data-dir ./run/data`,
		Run: func(cmd *cobra.Command, args []string) {
			serve(cmd, args, state)
		},
	}
	serveCmd.Flags().StringVar(&state.certDir, "cert-dir", "", certDirUsage)
	serveCmd.Flags().StringVar(&state.dataDir, "data-dir", "", dataDirUsage)
	serveCmd.Flags().StringVar(&state.interfacePolicyFile, "interface-policy-file", "", interfacePolicyFileUsage)
	state.rootCmd.AddCommand(serveCmd)
}

// serve runs Seed until it stops for good. An administrator's restart
// re-executes the binary in place, so the service manager counts no restart
// (D-SEED-126).
func serve(cmd *cobra.Command, args []string, state *cliState) {
	if err := reexec.Run(os.Args[1:], func() error { return runServe(cmd, args, state) }); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(serveStatus(exitCodeFor(err), os.Getenv("XPC_SERVICE_NAME")))
	}
}

// launchdLabel is the label in com.seed.plist. launchd puts it in XPC_SERVICE_NAME.
const launchdLabel = "com.seed"

// serveStatus is the status `serve` ends with. launchd cannot be told to leave
// a service down after exitNeedsOperator: it starts it again after every status
// but 0. So the job in com.seed.plist ends with 0. The error is in its log either
// way.
func serveStatus(code int, launchdJob string) int {
	if code == exitNeedsOperator && launchdJob == launchdLabel {
		return 0
	}
	return code
}

// exitForOperator ends a start that a setting makes fail, for the service
// manager not to repeat it.
func exitForOperator() {
	os.Exit(serveStatus(exitNeedsOperator, os.Getenv("XPC_SERVICE_NAME")))
}

// runServe runs Seed until it stops. It returns reexec.ErrRestart, with the
// lock, listener and database released, when an administrator asked for a
// restart.
func runServe(_ *cobra.Command, _ []string, state *cliState) error {
	// Take SIGHUP before any startup work, for the life of the process:
	// unhandled, it kills the process, and a certificate renewer may send it
	// while the database is still opening.
	reload := make(chan os.Signal, 1)
	notifyCertReload(reload)

	// Resolve config path using paths package
	configPath := paths.ResolveConfigPath(state.cfgFile, paths.ModeAuto)
	if err := checkServicePlace(configPath, state.dataDir); err != nil {
		return withExitCode(exitNeedsOperator, err)
	}

	locator := certLocator("")
	locator.Dir = state.certDir
	if err := checkStartedByHand(configPath, state.dataDir, locator.Resolve().Dir); err != nil {
		return withExitCode(exitNeedsOperator, err)
	}
	certDir, certErr := daemonCertDir(locator, runtime.GOOS)
	if certErr != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", certErr)
		os.Exit(1)
	}

	proxies, proxyErr := ratelimit.ParseTrustedProxies(state.trustedProxies)
	if proxyErr != nil {
		fmt.Fprintf(os.Stderr, "Error: --trusted-proxies: %v\n", proxyErr)
		exitForOperator()
	}

	// Take the single-instance lock before anything is opened. A second daemon
	// on the same install does NOT collide on the port — the +1..+9 fallback
	// (#69) hands it a neighbour — so it would otherwise open the same config
	// and the same SQLite file underneath the first one.
	lock, lockErr := instance.Acquire(lockDir(configPath))
	if lockErr != nil {
		if held, ok := errors.AsType[*instance.HeldError](lockErr); ok {
			fmt.Fprintf(os.Stderr, "Error: %v\n", held)
			os.Exit(exitRefused)
		}
		fmt.Fprintf(os.Stderr, "Error: could not take the single-instance lock: %v\n", lockErr)
		os.Exit(1)
	}
	defer func() { _ = lock.Release() }()

	icmpAvailable := checkICMPCapabilities()
	cfg := loadAndConfigureConfig(configPath)
	logPath := setupLogging(cfg)
	if err := refuseMixedStart(cfg); err != nil {
		return err
	}
	if err := openCredentialKeyring(cfg, configPath); err != nil {
		return err
	}

	netMgr := setupNetworkInterface(cfg, configPath)

	if proxies.Len() > 0 {
		logging.GetLogger().Info("Trusted proxies configured", "count", proxies.Len())
	}

	// Initialize database
	persist, err := initializeDatabase(cfg, lock)
	if err != nil {
		return err
	}

	// Initialize components
	components := initializeBackgroundComponents(cfg, persist)

	server := mustNewServer(api.Deps{
		Config:         cfg,
		ConfigPath:     configPath,
		LogPath:        logPath,
		CertDir:        certDir,
		DataDir:        state.dataDir,
		NetManager:     netMgr,
		ICMPAvailable:  icmpAvailable,
		TrustedProxies: proxies,
		Persistence:    persist,
		Background:     components,
		Interfaces:     state.interfaceStore(),
	})
	// Publish the address the listener settled on, so `seed license` and friends
	// can name it when they refuse, and an update can ask it there.
	server.SetBoundAddrObserver(func(addr netip.AddrPort, certificate string) {
		if addrErr := lock.Publish(addr, certificate); addrErr != nil {
			logging.GetLogger().Warn("Could not record the listening address on the instance lock", "error", addrErr)
		}
	})
	return runServerWithShutdown(server, cfg, components, reload)
}

// checkServicePlace refuses a configuration file or a data directory that the
// installed service was given for itself on Linux or macOS. It comes before
// anything there is opened or made: a release that starts there converts the data,
// and an update would restore the wrong one. A database path in the configuration
// file is no such setting, since an update reads that file too.
//
// dataDir is --data-dir. Without it the data is where the service works: the
// database's own path is relative.
func checkServicePlace(configPath, dataDir string) error {
	system := paths.Resolve(paths.ModeSystem)
	service := packagedService(system)
	if err := service.CheckDataDir(firstSet(dataDir, ".")); err != nil {
		return err
	}
	if filepath.Clean(configPath) != system.ConfigFile && service.Running() {
		return fmt.Errorf("%w: it reads its settings from %s, and its updates read them from %s. "+
			"Nothing in either was changed. Remove that setting, and keep the settings in %s",
			hostservice.ErrMovedData, configPath, system.ConfigFile, system.ConfigFile)
	}
	return nil
}

// checkStartedByHand refuses the installed Windows service's directories to a
// `seed serve` that is not that service: it would leave files there that the service
// then refuses. The configuration file is read only to see where it puts the data.
func checkStartedByHand(configPath, dataDir, certDir string) error {
	used := []string{configPath, ".", dataDir}
	cfg, err := config.Load(configPath)
	if err == nil {
		own := layoutFor(cfg, configPath, ".")
		used = append(used, own.DBPath, own.LogFile)
	}
	if err != nil || cfg.Server.CertFile == "" || cfg.Server.KeyFile == "" {
		used = append(used, certDir)
	}
	return packagedService(paths.Resolve(paths.ModeSystem)).CheckByHand(hostservice.ByHand{
		Service: serviceDirs(), Used: used,
		Own: `seed serve --config "C:\folder\seed.json" --cert-dir "C:\folder\certs" ` +
			`--data-dir "C:\folder\data", run in C:\folder`,
	})
}

// serviceDirs are the directories of the installed Windows service: its tree, and
// where a configuration file of its own and the database that one names are. Its
// settings are for administrators to read; to anybody else it seems to have none.
func serviceDirs() []string {
	if runtime.GOOS != "windows" {
		return nil
	}
	system := paths.Resolve(paths.ModeSystem)
	env, _ := winservice.InstalledEnvironment(paths.WindowsServiceName)
	configPath := firstSet(winservice.Setting(env, "SEED_CONFIG_PATH"), system.ConfigFile)
	dirs := []string{system.Root, filepath.Dir(configPath)}
	if cfg, err := config.Load(configPath); err == nil {
		dirs = append(dirs, filepath.Dir(layoutFor(cfg, configPath, system.Root).DBPath))
	}
	return dirs
}

func packagedService(system *paths.Paths) hostservice.Service {
	return hostservice.Service{
		Unit: "seed.service", Label: launchdLabel, Name: paths.WindowsServiceName, DataDir: system.DataDir,
	}
}

// mustNewServer builds the API server, exiting when a dependency is missing.
func mustNewServer(deps api.Deps) *api.Server {
	server, err := api.NewServer(deps)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Fatal: Failed to build the server: %v\n", err)
		os.Exit(1)
	}
	return server
}

func databasePath(cfg *config.Config) string {
	return firstSet(cfg.Database.Path, filepath.FromSlash(paths.DefaultDatabaseFile))
}

// refuseMixedStart is [checkState] for the service. It comes before anything is
// opened or created: the credential key may lie in the data directory too, and a
// missing one would be made anew.
func refuseMixedStart(cfg *config.Config) error {
	dbPath := databasePath(cfg)
	if err := checkState(dbPath); err != nil {
		logging.GetLogger().Error("Refusing to start: an update has to be finished first",
			"event", "update.unfinished", "path", dbPath, "error", err)
		return withExitCode(exitNeedsOperator, err)
	}
	return nil
}

// initializeDatabase opens the database, retires old default passwords in it
// and erases TOTP secrets that are not sealed, or fails the start. Seed does not run
// without it: signing in would fall back to the admin in the config file, whose
// password the database may have replaced and whose second factor only the
// database holds. An update waits for the start for as long as progress is told
// that a migration gets on.
func initializeDatabase(cfg *config.Config, progress database.Progress) (*app.Persistence, error) {
	dbPath := databasePath(cfg)
	dbConfig := database.DefaultConfig(dbPath)
	dbConfig.Progress = progress
	dataDir := filepath.Dir(dbPath)
	dbConfig.UndoRoom = func(grows uint64) error {
		return api.UpdateProduct().CheckUndoRoom(dataDir, version.GetVersion(), grows)
	}
	db, err := database.OpenWithConfig(dbConfig)
	if err != nil {
		tellUpdaterNoRoom(dataDir, err)
		logging.GetLogger().Error("Refusing to start: the database could not be opened",
			"event", "database.open_failed", "path", dbPath, "error", err)
		return nil, databaseStartError(err)
	}

	persist := app.NewPersistence(db)
	if err = retireStoredLegacyDefaults(context.Background(), persist); err != nil {
		_ = persist.Close()
		logging.GetLogger().Error("Refusing to start: the stored passwords could not be checked",
			"event", "auth.password.check_failed", "path", dbPath, "error", err)
		return nil, databaseStartError(fmt.Errorf("cannot check the stored passwords in %s: %w. "+
			"Check that its disk is mounted, writable and not full, then start Seed again", dbPath, err))
	}

	if err = clearUnsealedTOTPSecrets(context.Background(), persist); err != nil {
		_ = persist.Close()
		logging.GetLogger().Error("Refusing to start: the stored two-factor secrets could not be checked",
			"event", "auth.totp.check_failed", "path", dbPath, "error", err)
		return nil, databaseStartError(fmt.Errorf("cannot check the two-factor secrets stored in %s: %w. "+
			"Check that its disk is mounted, writable and not full, then start Seed again", dbPath, err))
	}

	logging.GetLogger().Info("Database initialized", "path", dbPath)
	return persist, nil
}

// tellUpdaterNoRoom has the updater put the previous version back at once, and wait
// for room, when that is why the database was not opened.
func tellUpdaterNoRoom(dataDir string, err error) {
	refused, ok := errors.AsType[*update.NoRoomError](err)
	if !ok {
		return
	}
	if tellErr := update.RefuseForRoom(dataDir, version.GetVersion(), refused); tellErr != nil {
		logging.GetLogger().Warn("The updater could not be told that the update needs more room",
			"event", "update.refusal_not_told", "error", tellErr)
	}
}

// retireStoredLegacyDefaults makes sure no user keeps the old default password
// as a live credential. One Argon2 per user, once per start, before anything
// can accept a sign-in.
func retireStoredLegacyDefaults(ctx context.Context, persist *app.Persistence) error {
	retired, err := app.RetireLegacyDefaultPasswords(ctx, persist)
	if err != nil {
		return err
	}
	if len(retired) > 0 {
		logging.GetLogger().WarnContext(ctx, "Users still had the old default password; it no longer works. "+
			"Reset them through setup or password recovery",
			"users", retired, "event", "auth.password.legacy_default_retired")
	}
	return nil
}

// clearUnsealedTOTPSecrets makes sure no TOTP secret that was stored in
// plaintext signs anyone in here. Whoever copied the database still has it.
func clearUnsealedTOTPSecrets(ctx context.Context, persist *app.Persistence) error {
	cleared, err := app.ClearUnsealedTOTPSecrets(ctx, persist)
	for _, username := range cleared {
		logging.GetLogger().WarnContext(ctx, "The stored two-factor secret was not encrypted and is erased. "+
			"Signing in needs a passkey, a sign-in reset by an administrator, or recovery on this machine",
			"username", username, "event", "auth.totp.secret_cleared")
	}
	return err
}

// databaseStartError gives a database Seed cannot use the exit status the
// service manager does not restart on, so a start that cannot succeed is not
// repeated. A locked database keeps the ordinary status: a retry may succeed.
func databaseStartError(err error) error {
	if database.IsLocked(err) {
		return err
	}
	return withExitCode(exitNeedsOperator, err)
}

// initializeBackgroundComponents creates all application components.
func initializeBackgroundComponents(cfg *config.Config, persist *app.Persistence) *api.BackgroundComponents {
	components := &api.BackgroundComponents{}

	// Reporting: report generation, templates, scheduling.
	components.Reporting = app.NewReporting(cfg, persist)
	logging.GetLogger().Info("Reporting module initialized")

	// Wi-Fi airspace visibility: holds the live airspace + Wi-Fi detector, fed by
	// the monitor-mode capture source. It is a producer into the shared anomaly
	// engine, which the server owns — the server injects the Coordinator during
	// init (ADR-0029), so construction here is airspace-only and cannot fail.
	wifiVis := app.NewWiFiVisibility()
	components.WiFiVisibility = wifiVis
	logging.GetLogger().Info("Wi-Fi visibility module initialized")

	// A Seed that was killed while it captured leaves the card off its network.
	// The Linux package's service gives it back itself; this covers a daemon
	// started any other way. The single-instance lock is held by now, and a Seed
	// with another configuration keeps the capture it is running.
	switch err := radio.New().RestoreAbandoned(context.Background()); {
	case errors.Is(err, radio.ErrInUse):
		logging.GetLogger().Info("Another Seed on this host is capturing Wi-Fi frames; its card is left alone")
	case err != nil:
		logging.GetLogger().Error("Giving back the Wi-Fi card of an earlier capture failed", "error", err)
	}

	// Monitor-mode capture is opt-in via a bring-your-own monitor interface
	// (third-party adapter): set SEED_WIFI_MONITOR_IFACE to the iface name. Unset
	// (the default) leaves the visibility endpoints serving an empty airspace;
	// capture also degrades gracefully if the iface is not in monitor mode or
	// libpcap is unavailable.
	if iface := os.Getenv("SEED_WIFI_MONITOR_IFACE"); iface != "" {
		// SEED_WIFI_MONITOR_AUTO=1 takes the interface's radio on start and gives
		// it back on stop (Linux); otherwise it must already be in monitor mode
		// (bring-your-own).
		autoEnable := os.Getenv("SEED_WIFI_MONITOR_AUTO") == "1"
		components.WiFiCapture = app.NewWiFiCapture(wifiVis, iface, autoEnable)
		logging.GetLogger().Info("Wi-Fi monitor capture configured",
			"iface", iface, "autoEnable", autoEnable)
	}

	return components
}

// checkICMPCapabilities checks for ICMP privileges and returns availability status.
// Note: Called before logging is initialized, so uses [fmt.Fprintf].
func checkICMPCapabilities() bool {
	if err := enumerate.CheckICMPPrivilegesWithMessage(); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: ICMP features disabled - %v\n", err)
		fmt.Fprintln(
			os.Stderr,
			"Warning: Running without ICMP privileges - ping features will be unavailable",
		)
		if runtime.GOOS == "windows" {
			fmt.Fprintln(os.Stderr, "For full functionality, run Seed as administrator")
			return false
		}
		fmt.Fprintln(os.Stderr, "For full functionality, run with: sudo ./seed")
		fmt.Fprintln(
			os.Stderr,
			"Or grant capability: sudo setcap cap_net_raw,cap_net_admin=+ep ./seed",
		)
		return false
	}
	return true
}

// setupLogging configures structured logging with secure permissions and rotation.
func setupLogging(cfg *config.Config) string {
	// Use configured log path, or default to logs/seed.log
	logPath := cfg.Logging.File
	if logPath == "" {
		logPath = filepath.FromSlash(paths.DefaultLogFile)
	}

	if err := os.MkdirAll(filepath.Dir(logPath), 0o750); err != nil {
		fmt.Fprintf(os.Stderr, "Fatal: Failed to create log directory: %v\n", err)
		os.Exit(1)
	}

	if _, statErr := os.Stat(logPath); os.IsNotExist(statErr) {
		f, openErr := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY, 0o600)
		if openErr != nil {
			fmt.Fprintf(
				os.Stderr,
				"Fatal: Failed to create log file with secure permissions: %v\n",
				openErr,
			)
			os.Exit(1)
		}
		_ = f.Close()
	} else if chmodErr := os.Chmod(logPath, 0o600); chmodErr != nil {
		fmt.Fprintf(os.Stderr, "Warning: Failed to set secure permissions on existing log file: %v\n", chmodErr)
	}

	// Use logging config from config file if available, otherwise defaults
	logCfg := &logging.LoggingConfig{
		Level:      cfg.Logging.Level,
		Format:     cfg.Logging.Format,
		AddSource:  cfg.Logging.AddSource,
		File:       logPath,
		MaxSize:    cfg.Logging.MaxSize,
		MaxBackups: cfg.Logging.MaxBackups,
		MaxAge:     cfg.Logging.MaxAge,
		Compress:   cfg.Logging.Compress,
	}

	// Initialize logger with broadcaster to enable log streaming to frontend (#959)
	broadcaster := logging.InitBroadcaster(logBroadcasterBufferSize)
	if err := logging.InitLoggerWithBroadcaster(logCfg, broadcaster); err != nil {
		fmt.Fprintf(os.Stderr, "Fatal: Failed to initialize logger: %v\n", err)
		os.Exit(1)
	}

	logging.GetLogger().Info("Seed starting", "version", version.GetVersion(), "log_path", logPath)

	return logPath
}

// loadAndConfigureConfig loads configuration and applies necessary modifications.
// Note: Called before logging is initialized, so uses [fmt.Fprintf] for errors.
func loadAndConfigureConfig(configPath string) *config.Config {
	cfg, _, err := config.EnsureConfig(configPath, auth.IsDefaultPasswordHash)
	if err != nil && !errors.Is(err, config.ErrInsecureCredentials) {
		fmt.Fprintf(os.Stderr, "Fatal: Failed to load configuration: %v\n", err)
		exitForOperator()
	}

	retired, retireErr := retireLegacyDefault(cfg, func() error { return cfg.Save(configPath) })
	if retireErr != nil {
		fmt.Fprintf(os.Stderr, "Fatal: %v\n", retireErr)
		os.Exit(1)
	}
	if retired {
		fmt.Fprintln(os.Stderr, legacyDefaultNotice)
		err = config.ErrInsecureCredentials
	}

	if errors.Is(err, config.ErrInsecureCredentials) {
		fmt.Fprintln(
			os.Stderr,
			"Initial setup required - visit the web UI to set your admin password",
		)
		printSetupBanner(os.Stderr, cfg.Server.Port)
		// Set placeholder hash to pass validation - wizard will set the real password
		cfg.Auth.DefaultPasswordHash = auth.SetupModePlaceholder
	}

	if validateErr := cfg.Validate(); validateErr != nil {
		fmt.Fprintf(os.Stderr, "Fatal: Invalid configuration: %v\n", validateErr)
		exitForOperator()
	}

	return cfg
}

// openCredentialKeyring loads or creates the key that seals stored secrets
// (ADR-0015), or fails the start: secrets saved under a temporary key are lost
// at the next one.
func openCredentialKeyring(cfg *config.Config, configPath string) error {
	if err := cfg.InitCredentialKeyring(filepath.Dir(configPath)); err != nil {
		logging.GetLogger().Error("Refusing to start: the credential key could not be used",
			"event", "keyring.open_failed", "error", err)
		return withExitCode(exitNeedsOperator, err)
	}
	return nil
}

// setupNetworkInterface initializes the network manager and finds an active interface.
// #756: Auto-detects available interfaces; uses config default if valid, otherwise selects best available.
func setupNetworkInterface(cfg *config.Config, configPath string) *netif.Manager {
	// #756: Try configured default first, but fall back to auto-detection if invalid
	initialInterface := cfg.Interface.Default
	if initialInterface == "" {
		// Use config's GetActiveInterface which does auto-detection
		detected, usedFallback := cfg.GetActiveInterface()
		if detected != "" {
			if usedFallback {
				logging.GetLogger().Info("Auto-detected active interface", "interface", detected)
			}
			initialInterface = detected
		}
	}

	// Still require at least some interface to start with
	if initialInterface == "" {
		logging.GetLogger().
			Error("No network interface found - please ensure at least one interface is up with an IP address")
		os.Exit(1)
	}

	netMgr, err := netif.NewManager(initialInterface)
	if err != nil {
		logging.GetLogger().Error("Failed to initialize network manager", "error", err)
		os.Exit(1)
	}

	preferred := append([]string{initialInterface}, cfg.Interface.Fallbacks...)
	activeInterface := findActiveInterface(
		netMgr,
		preferred,
		cfg.Interface.StartupRetries,
		cfg.Interface.StartupRetryWait,
	)

	if activeInterface == "" {
		logAvailableInterfaces(netMgr)
	} else {
		applyActiveInterface(cfg, netMgr, activeInterface, configPath)
	}

	return netMgr
}

// findActiveInterface attempts to find an active network interface with retries.
func findActiveInterface(
	netMgr *netif.Manager,
	preferred []string,
	maxRetries int,
	retryWait time.Duration,
) string {
	activeInterface := netMgr.FindFirstAvailable(preferred)
	for retryCount := 0; activeInterface == "" && retryCount < maxRetries; retryCount++ {
		logging.GetLogger().
			Warn("No active network interface found, retrying", "retry_wait", retryWait)
		time.Sleep(retryWait)
		activeInterface = netMgr.FindFirstAvailable(preferred)
	}
	return activeInterface
}

// logAvailableInterfaces logs available interfaces grouped by type and status.
func logAvailableInterfaces(netMgr *netif.Manager) {
	logging.GetLogger().Error("No active network interface found after multiple attempts")
	logging.GetLogger().
		Info("Please check your network configuration and ensure at least one interface is up")

	type ifaceGroup struct{ Type, Status string }
	grouped := make(map[ifaceGroup][]string)
	for _, iface := range netMgr.GetInterfaces() {
		status := "down"
		if iface.Up {
			status = "up"
		}
		key := ifaceGroup{Type: string(iface.Type), Status: status}
		grouped[key] = append(grouped[key], iface.Name)
	}
	for group, names := range grouped {
		logging.GetLogger().
			Info("Available interfaces", "type", group.Type, "status", group.Status, "names", names)
	}
}

// applyActiveInterface sets the active interface and optionally saves to config.
// #756: Interface selection persists to profile, not global config.
func applyActiveInterface(
	cfg *config.Config,
	netMgr *netif.Manager,
	activeInterface, configPath string,
) {
	if activeInterface != cfg.Interface.Default {
		logging.GetLogger().Info("Using detected active interface instead of configured default",
			"active", activeInterface, "configured", cfg.Interface.Default)
		cfg.Interface.Default = activeInterface
		if err := cfg.Save(configPath); err != nil {
			logging.GetLogger().Warn("Failed to save updated interface to config", "error", err)
		} else {
			logging.GetLogger().Info("Updated config with active interface", "interface", activeInterface)
		}
	}
	if err := netMgr.SetCurrentInterface(activeInterface); err != nil {
		logging.GetLogger().
			Warn("Failed to set active interface", "interface", activeInterface, "error", err)
	}
}

// gracefulServer is the part of api.Server that a stop uses, taken as an
// interface so the shutdown order below is testable without standing up a real
// server.
type gracefulServer interface {
	Shutdown(ctx context.Context) error
	CloseDatabase(ctx context.Context)
}

// stopServing drains the HTTP server and only then stops the background
// components (#2748). The other way round — which is what this did until the
// drain was moved ahead of it — takes the report scheduler, the Wi-Fi loops and
// the outbox relay away from requests that are still in flight when SIGTERM
// arrives. A failed drain is reported and the components are stopped anyway:
// leaving them running would leak the goroutines the drain was protecting. The
// database closes last, because the components write to it as they stop.
func stopServing(ctx context.Context, server gracefulServer, stopComponents func(context.Context) error) {
	if err := server.Shutdown(ctx); err != nil {
		logging.GetLogger().ErrorContext(ctx, "Error during shutdown", "error", err)
	}

	if stopComponents != nil {
		logging.GetLogger().InfoContext(ctx, "Stopping components...")
		if err := stopComponents(ctx); err != nil {
			logging.GetLogger().ErrorContext(ctx, "Error stopping components", "error", err)
		}
	}
	server.CloseDatabase(ctx)
}

// runServerWithShutdown starts the server and shuts it down gracefully on a
// stop signal or an administrator's restart request, returning
// reexec.ErrRestart for the latter. A signal on reload re-reads the TLS
// certificate and keeps serving.
func runServerWithShutdown(
	server *api.Server, cfg *config.Config, components *api.BackgroundComponents, reload <-chan os.Signal,
) error {
	if components != nil {
		if err := components.Load(context.Background()); err != nil {
			logging.GetLogger().Error("Failed to load components", "error", err)
			os.Exit(1)
		}
	}

	serverErrors := make(chan error, 1)
	go func() {
		logging.GetLogger().
			Info("Starting HTTPS server", "port", cfg.Server.Port)
		serverErrors <- server.Start()
	}()

	sigChan := make(chan os.Signal, signalChannelBufferSize)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sigChan)

	restart := false
wait:
	for {
		select {
		case err := <-serverErrors:
			if err != nil {
				logging.GetLogger().Error("Server error", "error", err)
				return startupFailure(err)
			}
			logging.GetLogger().Info("Seed stopped")
			return nil
		case <-reload:
			reloadCertificate(server)
		case sig := <-sigChan:
			logging.GetLogger().
				Info("Received signal, shutting down gracefully (press Ctrl+C again to force)", "signal", sig)

			go func() {
				<-sigChan
				logging.GetLogger().Info("Force quitting...")
				os.Exit(1)
			}()
			break wait
		case <-server.RestartRequested():
			logging.GetLogger().Info("Restarting Seed", "event", "service.restarting")
			restart = true
			break wait
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeoutSeconds*time.Second)
	defer cancel()
	var stopComponents func(context.Context) error
	if components != nil {
		stopComponents = components.Stop
	}
	stopServing(shutdownCtx, server, stopComponents)

	logging.GetLogger().Info("Seed stopped")
	if restart {
		return reexec.ErrRestart
	}
	return nil
}

// reloadCertificate serves the certificate files as they are now. A pair that
// does not load leaves the previous one serving.
func reloadCertificate(server *api.Server) {
	if err := server.ReloadCertificate(); err != nil {
		logging.GetLogger().Warn("TLS certificate not reloaded; the previous one keeps serving",
			"event", "tls.certificate.reload_failed", "error", err)
	}
}

// printSetupBanner displays a message directing users to the web UI for setup.
func printSetupBanner(w io.Writer, port int) {
	banner := `
╔══════════════════════════════════════════════════════════════════╗
║                       SEED - INITIAL SETUP                       ║
║               Mustard Seed Networks                              ║
╠══════════════════════════════════════════════════════════════════╣
║                                                                  ║
║  Welcome to Seed! Initial setup is required.                     ║
║                                                                  ║
║  Please open your web browser and navigate to:                   ║
║                                                                  ║
║    %s://localhost:%-42d ║
║                                                                  ║
║  The wizard first asks for the one-time setup code Seed          ║
║  writes to setup/setup-code in its data directory; the page      ║
║  shows the command that prints it. Then set your admin password. ║
║                                                                  ║
╚══════════════════════════════════════════════════════════════════╝
`
	fmt.Fprintf(w, banner, "https", port)
}

// startupFailure is what the operator reads when the daemon cannot serve: the
// classified cause and its next step (port in use, a certificate directory it
// cannot read) when there is one, the error itself otherwise.
func startupFailure(err error) error {
	if e := classify.Cause(err); e != nil {
		return e
	}
	return err
}
