//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/instance"
	"github.com/MustardSeedNetworks/foundation/pkg/ratelimit"
	"github.com/MustardSeedNetworks/foundation/pkg/securedir"
	"github.com/MustardSeedNetworks/foundation/pkg/winservice"
	"github.com/spf13/cobra"

	api "github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/netif"
	"github.com/MustardSeedNetworks/seed/internal/paths"
)

const (
	// windowsServiceName is the internal service name used by Windows SCM.
	windowsServiceName = paths.WindowsServiceName

	// windowsDisplayName is the human-readable service name shown in services.msc.
	windowsDisplayName = "Seed Network Diagnostic Service"

	// windowsDescription is the detailed description shown in service properties.
	windowsDescription = "Network diagnostics and monitoring service by Mustard Seed Networks"

	// serviceStopTimeout is the maximum time to wait for graceful shutdown.
	serviceStopTimeout = 30 * time.Second

	// The SCM restarts a service that fails (stops without being asked) twice
	// within serviceFailureResetPeriod, then leaves it stopped for an
	// administrator to look at.
	serviceRestartDelay       = 10 * time.Second
	serviceMaxRestarts        = 2
	serviceFailureResetPeriod = 24 * time.Hour
)

// seedService is the service as the SCM registers it. It runs as LocalSystem,
// so foundation refuses to register a binary outside the install directory:
// one an unprivileged user can replace would be a path to SYSTEM.
func seedService() winservice.Service {
	return winservice.Service{
		Name:        windowsServiceName,
		DisplayName: windowsDisplayName,
		Description: windowsDescription,
		Args:        []string{"service", "run"},
		InstallDir:  paths.Resolve(paths.ModeSystem).BinaryDir,
		Recovery: winservice.Recovery{
			RestartDelay: serviceRestartDelay,
			MaxRestarts:  serviceMaxRestarts,
			ResetPeriod:  serviceFailureResetPeriod,
		},
	}
}

// seedProgram is Seed running inside the service.
type seedProgram struct {
	state      *cliState
	configPath string
	certDir    string
	dirs       *paths.Paths
	lock       *instance.Lock
	config     *config.Config
	server     *api.Server
	components *api.BackgroundComponents
}

// prepare does every check that can refuse a start, before the SCM is told
// the service is running, so a refusal fails `seed service start` instead of
// reporting success. It returns the function that serves until stopped.
func (p *seedProgram) prepare() (func(context.Context) error, error) {
	// ModeSystem, not ModeAuto: os.Getuid is -1 on Windows, so auto-detection
	// said "user" and put the config and keys under the profile of the
	// account the service runs as.
	system := paths.Resolve(paths.ModeSystem)
	sp, err := prepareServiceDirs(system, securedir.Options{})
	if err != nil {
		return nil, err
	}
	// The SCM starts the service in C:\Windows\System32. Every storage path in
	// the config is made absolute below; this catches the ones that are code
	// constants, such as the report directory, so none can fall back there.
	if chdirErr := os.Chdir(sp.Root); chdirErr != nil {
		return nil, fmt.Errorf("enter service directory: %w", chdirErr)
	}
	// The same locator install-ca reads; its installed candidate is this
	// directory, and FirstRun keeps the first start out of System32.
	certs := certLocator("")
	certs.FirstRun = sp.CertDir
	if p.certDir, err = daemonCertDir(certs, runtime.GOOS); err != nil {
		return nil, err
	}
	p.configPath = paths.ResolveConfigPath(p.state.cfgFile, paths.ModeSystem)
	if sameConfigPath(p.configPath, system.ConfigFile) {
		p.configPath = sp.ConfigFile
	}
	// The single-instance lock is what `seed status` and the write guards read.
	// Without it a console could not tell the service from nothing running.
	lock, err := instance.Acquire(lockDir(p.configPath))
	if err != nil {
		return nil, fmt.Errorf("take the single-instance lock: %w", err)
	}
	cfg, err := loadAndConfigureConfigForService(p.configPath, securedir.Options{})
	if err != nil {
		_ = lock.Release()
		return nil, err
	}
	anchorServicePaths(cfg, sp)
	p.lock = lock
	p.dirs = sp
	p.config = cfg
	return p.run, nil
}

// run serves until ctx is cancelled by a stop request. Windows cannot replace
// a running process image, so an administrator's restart runs Seed again
// inside the service with a freshly read config: the service stays RUNNING.
// An error ends the service as failed, which is what the recovery actions
// restart. The instance lock is held throughout.
func (p *seedProgram) run(ctx context.Context) error {
	defer func() { _ = p.lock.Release() }()
	for {
		restart, err := p.runOnce(ctx)
		if err != nil || !restart {
			return err
		}
		logging.GetLogger().InfoContext(ctx, "Restarting Seed inside the service", "event", "service.restarting")
		cfg, err := loadAndConfigureConfigForService(p.configPath, securedir.Options{})
		if err != nil {
			return fmt.Errorf("restart refused: the config could not be read: %w", err)
		}
		anchorServicePaths(cfg, p.dirs)
		p.config = cfg
	}
}

// runOnce runs Seed until the service is stopped, the server fails or an
// administrator asks for a restart, and reports whether it was a restart.
func (p *seedProgram) runOnce(ctx context.Context) (bool, error) {
	configPath := p.configPath
	cfg := p.config
	logPath := setupLoggingForService(cfg)

	netMgr := setupNetworkInterfaceForService(cfg, configPath)

	proxies, err := ratelimit.ParseTrustedProxies(p.state.trustedProxies)
	if err != nil {
		return false, fmt.Errorf("invalid --trusted-proxies: %w", err)
	}
	if proxies.Len() > 0 {
		logging.GetLogger().InfoContext(ctx, "Trusted proxies configured", "count", proxies.Len())
	}

	// Initialize database
	persist := initializeDatabaseForService(cfg)

	// Initialize components
	p.components = initializeBackgroundComponentsForService(cfg, persist)

	server, err := api.NewServer(api.Deps{
		Config:         cfg,
		ConfigPath:     configPath,
		LogPath:        logPath,
		CertDir:        p.certDir,
		NetManager:     netMgr,
		ICMPAvailable:  true,
		TrustedProxies: proxies,
		Persistence:    persist,
		Background:     p.components,
	})
	if err != nil {
		return false, fmt.Errorf("build the server: %w", err)
	}
	p.server = server
	server.SetBoundPortObserver(func(port int) {
		if setErr := p.lock.SetPort(port); setErr != nil {
			logging.GetLogger().WarnContext(ctx, "Could not publish the bound port", "error", setErr)
		}
	})

	if p.components != nil {
		if err = p.components.Start(ctx); err != nil {
			return false, fmt.Errorf("start components: %w", err)
		}
		logging.GetLogger().InfoContext(ctx, "All components started successfully")
	}

	// Start server in goroutine
	serverErrors := make(chan error, 1)
	go func() {
		logging.GetLogger().InfoContext(ctx, "Starting HTTPS server", "port", cfg.Server.Port)
		serverErrors <- p.server.Start()
	}()

	// Wait for a stop request, a restart request or a server error.
	restart := false
	select {
	case err = <-serverErrors:
		if err == nil {
			return false, errors.New("the HTTPS server stopped")
		}
		return false, fmt.Errorf("the HTTPS server stopped: %w", err)
	case <-ctx.Done():
		logging.GetLogger().InfoContext(ctx, "Service stop requested, shutting down...")
	case <-server.RestartRequested():
		restart = true
	}

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), serviceStopTimeout)
	defer cancel()
	// The service carried its own copy of the shutdown sequence, with the
	// same wrong order runServerWithShutdown had (#2748). One seam now.
	var stopComponents func() error
	if p.components != nil {
		stopComponents = p.components.Stop
	}
	stopServing(shutdownCtx, p.server, stopComponents)

	logging.GetLogger().InfoContext(ctx, "Seed service stopped")
	return restart, nil
}

// setupLoggingForService configures logging for Windows service mode.
func setupLoggingForService(cfg *config.Config) string {
	logPath := cfg.Logging.File

	_ = os.MkdirAll(filepath.Dir(logPath), 0o750)

	// A service has no console: os.Stdout is an invalid handle, and InitLogger
	// writes to stdout ahead of the file through an io.MultiWriter, which stops
	// at the first error. Without the discard writer the log file was never
	// written.
	logCfg := &logging.LoggingConfig{
		Level:      cfg.Logging.Level,
		Format:     cfg.Logging.Format,
		AddSource:  cfg.Logging.AddSource,
		File:       logPath,
		Writer:     io.Discard,
		MaxSize:    cfg.Logging.MaxSize,
		MaxBackups: cfg.Logging.MaxBackups,
		MaxAge:     cfg.Logging.MaxAge,
		Compress:   cfg.Logging.Compress,
	}

	broadcaster := logging.InitBroadcaster(logBroadcasterBufferSize)
	_ = logging.InitLoggerWithBroadcaster(logCfg, broadcaster)

	return logPath
}

// setupNetworkInterfaceForService initializes network interface without console output.
func setupNetworkInterfaceForService(cfg *config.Config, configPath string) *netif.Manager {
	initialInterface := cfg.Interface.Default
	if initialInterface == "" {
		detected, _ := cfg.GetActiveInterface()
		if detected != "" {
			initialInterface = detected
		}
	}

	if initialInterface == "" {
		logging.GetLogger().Error("No network interface found")
		return nil
	}

	netMgr, err := netif.NewManager(initialInterface)
	if err != nil {
		logging.GetLogger().Error("Failed to initialize network manager", "error", err)
		return nil
	}

	preferred := append([]string{initialInterface}, cfg.Interface.Fallbacks...)
	activeInterface := netMgr.FindFirstAvailable(preferred)

	if activeInterface != "" && activeInterface != cfg.Interface.Default {
		cfg.Interface.Default = activeInterface
		_ = savePrivateConfig(cfg, configPath, securedir.Options{})
		_ = netMgr.SetCurrentInterface(activeInterface)
	}

	return netMgr
}

// initializeDatabaseForService initializes database for service mode.
func initializeDatabaseForService(cfg *config.Config) *app.Persistence {
	dbPath := cfg.Database.Path
	db, err := database.OpenWithAutoRebuild(dbPath)
	if err != nil {
		logging.GetLogger().Error("Failed to open database", "path", dbPath, "error", err)
		return nil
	}

	logging.GetLogger().Info("Database initialized", "path", dbPath)
	return app.NewPersistence(db)
}

// initializeBackgroundComponentsForService creates all application components.
func initializeBackgroundComponentsForService(cfg *config.Config, persist *app.Persistence) *api.BackgroundComponents {
	components := &api.BackgroundComponents{}

	components.Reporting = app.NewReporting(cfg, persist)

	return components
}

func initServiceCmd(state *cliState) {
	serviceCmd := &cobra.Command{
		Use:   "service",
		Short: "Windows service management commands",
		Long:  `Manage the Seed Windows service (install, uninstall, start, stop, run).`,
	}
	actions := []struct {
		use, short, long string
		run              func() error
	}{
		{
			"run", "Run as Windows service (internal use)",
			`This command is called by the Windows Service Manager. Do not run directly.`,
			func() error { return seedService().Run((&seedProgram{state: state}).prepare) },
		},
		{
			"install", "Install as Windows service",
			`Install Seed as a Windows service that starts automatically on boot, or
point an existing registration at this binary.`,
			installWindowsService,
		},
		{
			"uninstall",
			"Uninstall Windows service",
			`Stop and remove the Seed Windows service.`,
			uninstallWindowsService,
		},
		{"start", "Start Windows service", `Start the Seed Windows service.`, startWindowsService},
		{"stop", "Stop Windows service", `Stop the Seed Windows service.`, stopWindowsService},
		{
			"status",
			"Show Windows service status",
			`Display the current status of the Seed Windows service.`,
			showWindowsServiceStatus,
		},
	}
	for _, action := range actions {
		serviceCmd.AddCommand(&cobra.Command{
			Use:   action.use,
			Short: action.short,
			Long:  action.long,
			Run: func(_ *cobra.Command, _ []string) {
				if err := action.run(); err != nil {
					fmt.Fprintf(os.Stderr, "%v\n", err)
					os.Exit(1)
				}
			},
		})
	}
	state.rootCmd.AddCommand(serviceCmd)
}

// notInstalledHint names the command that fixes a missing registration.
func notInstalledHint(err error) error {
	if errors.Is(err, winservice.ErrNotInstalled) {
		return fmt.Errorf("%w: run 'seed service install'", err)
	}
	return err
}

func installWindowsService() error {
	created, err := seedService().Install()
	if errors.Is(err, winservice.ErrOutsideInstallDir) {
		return fmt.Errorf("%w; run install.ps1 from the release archive, which copies seed.exe there", err)
	}
	if err != nil {
		return err
	}
	if !created {
		fmt.Fprintln(os.Stdout, "Service updated to run this binary.")
		return nil
	}
	fmt.Fprintln(os.Stdout, "Service installed. It starts automatically at boot.")
	fmt.Fprintln(os.Stdout, "")
	fmt.Fprintln(os.Stdout, "To start it now:")
	fmt.Fprintln(os.Stdout, "  seed service start")
	return nil
}

func uninstallWindowsService() error {
	if err := seedService().Uninstall(); err != nil {
		return err
	}
	untrustCertificate(context.Background())
	fmt.Fprintln(os.Stdout, "Service uninstalled successfully.")
	return nil
}

func startWindowsService() error {
	if err := seedService().Start(); err != nil {
		return fmt.Errorf("the service did not start (see the Application event log): %w", notInstalledHint(err))
	}
	fmt.Fprintln(os.Stdout, "Service started.")
	return nil
}

func stopWindowsService() error {
	if err := seedService().Stop(); err != nil {
		return notInstalledHint(err)
	}
	fmt.Fprintln(os.Stdout, "Service stopped.")
	return nil
}

func showWindowsServiceStatus() error {
	state, err := seedService().Status()
	if err != nil {
		return notInstalledHint(err)
	}
	fmt.Fprintf(os.Stdout, "Service: %s\n", windowsDisplayName)
	fmt.Fprintf(os.Stdout, "Status:  %s\n", state)
	return nil
}
