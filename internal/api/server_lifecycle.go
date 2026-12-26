package api

// server_lifecycle.go contains the HTTPS server lifecycle and the self-signed
// fallback certificate generator.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver"
	"github.com/MustardSeedNetworks/roots/pkg/supervise"

	"github.com/MustardSeedNetworks/seed/internal/engine"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/paths"
)

// Start starts the HTTPS server.
// startBackgroundEngines fires up every engine registered with the
// service container's engine.Registry — probe + retention today,
// snmp-poller + listeners as they land. Lifecycle ordering is
// established at registration time; Registry.Start brings them up
// in that order and rolls back already-started engines if any one
// fails. Non-fatal: a failed Start logs a warning and the API
// surface stays available. Extracted from Start() to keep that
// function under the gocognit complexity limit.
//
// V1.0 NMS expansion — Stage A3.5d.
func (s *Server) startBackgroundEngines() {
	if s.engines == nil {
		return
	}
	if err := s.engines.Start(context.Background()); err != nil {
		logging.GetLogger().Warn("engine registry start failed", "error", err)
		return
	}
	logging.GetLogger().Info("engine registry started",
		"engines", engineNames(s.engines.Engines()))
}

// engineNames extracts Name() from each engine for structured-log
// emission without leaking the engine pointers.
func engineNames(engines []engine.Engine) []string {
	out := make([]string, 0, len(engines))
	for _, e := range engines {
		out = append(out, e.Name())
	}
	return out
}

// Handler returns the fully composed HTTP handler: the registry behind the
// global headers. Both Start (production) and characterization tests use this
// so they exercise the identical chain.
//
// Stack (outermost → innermost): security headers → body limit → CORS → i18n
// → the Registrar (request ID → access log → panic recovery → mux → each
// route's own limiter / auth / method / CSRF / feature / scope / body cap).
func (s *Server) Handler() http.Handler {
	return s.transport(i18n.Middleware()(s.routes.Handler()))
}

// Start serves HTTPS via startHTTPS and brings everything else online with
// startWork. It blocks until the listener is drained or fails.
// It returns nil once Shutdown has drained the listener, and the listener's
// error if it fails to bind, may not serve or stops serving on its own.
func (s *Server) Start() error {
	srv := &http.Server{
		Handler:      s.Handler(),
		ReadTimeout:  serverReadTimeoutSec * time.Second,
		WriteTimeout: serverWriteTimeoutMin * time.Minute, // Increased for large file downloads/exports (fixes #529)
		IdleTimeout:  serverIdleTimeoutSec * time.Second,
	}

	// WebSocket hub already running (started in NewServer to fix #512 race condition)
	// Start WebSocket broadcast loop
	s.startBroadcastLoop()

	// Read every sweep the service drives: its startup sweep, the rescan
	// ticker and an interface change — learning target networks (seed#2695)
	// and promoting the devices that answered SNMP (seed#2692). Registered
	// before anything can start a sweep.
	s.discoveryService().SetSweepObserver(s.afterSweep)

	return s.startHTTPS(srv, s.startWork)
}

// startWork starts the link monitor(s), discovery service, VLAN traffic monitor,
// background engines and components, and kicks off an initial discovery scan when
// network discovery is enabled. A failure to start any individual subsystem is
// logged and does not end the server.
//
// All of them save things, so it runs only once the server serves. Until then an
// updater may take the data for data that nobody has worked with, and put the older
// data back without a copy.
//
// A Shutdown that came first has nothing left to stop, so nothing starts any more.
func (s *Server) startWork() {
	s.working.Lock()
	defer s.working.Unlock()
	if s.stopping {
		return
	}

	// Start link state monitor
	if err := s.linkMonitor().Start(); err != nil {
		logging.GetLogger().Warn("Link monitor failed to start", "error", err)
	} else {
		logging.GetLogger().Info("Link monitor started",
			"interface", s.currentInterface(),
			"state", s.linkMonitor().GetState())
	}

	// Start the multi-interface monitor pool (Pro multi_interface fan-out,
	// seed#1192 / follow-up #1214). The pool was reconciled to the active
	// profile's interface set in NewServer; Start polls each child monitor
	// concurrently so the runtime can observe state changes across N
	// interfaces. A single monitor (the current one) is the common Free / Starter
	// case — the pool gracefully handles that with one child.
	if pool := s.linkMonPool; pool != nil {
		if err := pool.Start(); err != nil {
			logging.GetLogger().Warn("Link monitor pool: partial start", "error", err)
		} else {
			logging.GetLogger().Info("Link monitor pool started",
				"interfaces", pool.Interfaces())
		}
	}

	s.followNetwork()

	s.startDiscoveryService()
	s.syncRogueDetector()
	s.startDHCPMonitor()

	// A running service has already swept the shared registry at startup
	// (seed#2831); a second sweep here only collided with it. Sweep directly
	// when the service could not start, so /api/security/devices/status still
	// reports a subnet without a manual scan.
	if s.config.NetworkDiscovery.Enabled && !s.discoveryService().IsRunning() {
		s.startInitialScan()
	}

	s.startBackgroundEngines()
	s.removeOldSettings()
	s.startInterfaceReturn()

	if s.background != nil {
		s.background.Start(context.Background())
		logging.GetLogger().Info("Background components started")
	}
}

// removeOldSettings takes the settings this version no longer has out of the
// settings file. Seed runs all the same when it cannot.
func (s *Server) removeOldSettings() {
	removed, err := s.config.RemoveOldSettings(s.configPath)
	switch {
	case err != nil:
		logging.GetLogger().Warn("Settings this version no longer has stay in the settings file",
			"event", "config.old_settings_kept", "path", s.configPath, "error", err)
	case removed:
		logging.GetLogger().Info("Removed the settings this version no longer has from the settings file",
			"event", "config.old_settings_removed", "path", s.configPath)
	}
}

// answering takes back the updater's mark that this release has not answered yet.
func (s *Server) answering() error {
	if s.updates == nil {
		return nil
	}
	return UpdateProduct().Answering(s.updates.dir)()
}

// startDiscoveryService starts the unified discovery service, whose passive
// listeners capture on the discovery interface, unless that interface is not
// approved: then it logs why and stays stopped until the interface is
// approved and chosen again.
func (s *Server) startDiscoveryService() {
	if s.deviceDiscovery() != nil &&
		!s.backgroundInterfaceApproved("discovery service", s.deviceDiscovery().GetInterfaceName(), actionDiscovery) {
		return
	}
	if err := s.discoveryService().Start(); err != nil {
		logging.GetLogger().
			Warn("Discovery service failed to start (may require root)", "error", err)
		return
	}
	logging.GetLogger().Info("Discovery service started",
		"methods", s.discoveryService().GetStatus().ActiveMethods)
}

// syncRogueDetector starts the rogue DHCP detector when it is turned on in the
// config and stops it when it is turned off. It never starts on an interface
// no administrator approved: that is logged, and choosing the interface once it
// is approved starts it.
func (s *Server) syncRogueDetector() {
	detector := s.rogueDetector()
	if detector == nil {
		return
	}
	running := detector.IsRunning()
	switch {
	case !s.securitySettings.RogueEnabled():
		if running {
			_ = detector.Stop()
		}
	case running:
	case s.backgroundInterfaceApproved("rogue DHCP detector", detector.GetConfig().Interface, actionRogueDHCP):
		if err := detector.Start(); err != nil {
			logging.GetLogger().Warn("Rogue DHCP detector failed to start", "error", err)
		}
	}
}

// startListeners starts what could not listen before, because the interface was
// down or not there. A capture that runs outlives a link drop by itself.
func (s *Server) startListeners() {
	s.working.Lock()
	defer s.working.Unlock()
	if s.stopping {
		return
	}
	s.choice.mu.Lock() // not while moveListeners moves them
	defer s.choice.mu.Unlock()
	s.startDHCPMonitor()
	s.syncRogueDetector()
}

// startDHCPMonitor measures the DHCP exchanges of the monitor's interface, if an
// administrator approved it.
func (s *Server) startDHCPMonitor() {
	monitor := s.dhcpMonitor()
	if monitor == nil || !s.backgroundInterfaceApproved("DHCP times", monitor.Interface(), actionDHCPTimes) {
		return
	}
	if err := monitor.Start(); err != nil {
		logging.GetLogger().Warn("DHCP times are not measured", "error", err)
	}
}

// startInitialScan runs the one-shot startup sweep under its own supervisor
// (#2748) so a panic in the scan path is logged and contained instead of
// killing the daemon.
//
// Its own group, not the background components' one: the scan is a one-shot
// with its own timeout, and supervise.Fatal on a shared group would stop the
// outbox relay, the report scheduler and the Wi-Fi loops because a sweep
// faulted — worse than the crash it replaces. Nothing waits on it at shutdown
// either, exactly as the bare goroutine it replaces did not: the scan's own
// timeout bounds it, and blocking shutdown on a sweep that ignores its context
// would trade a crash for a hang.
func (s *Server) startInitialScan() {
	group := supervise.New(logging.GetLogger())
	group.Add("initial-scan", supervise.Fatal, func(scanCtx context.Context) error {
		logging.GetLogger().InfoContext(scanCtx, "Triggering initial device discovery scan on startup")
		if err := s.deviceDiscovery().Scan(scanCtx); err != nil {
			logging.GetLogger().WarnContext(scanCtx, "Initial device discovery scan failed", "error", err)
			return nil
		}
		logging.GetLogger().InfoContext(scanCtx, "Initial device discovery scan completed",
			"deviceCount", s.deviceDiscovery().Count())
		return nil
	})
	group.Start(context.Background())
}

// SetBoundAddrObserver registers the callback that receives where the
// listener actually is, once the +1..+9 fallback has settled, and the fingerprint
// of the certificate it serves. It is how cmd/seed publishes both on the
// single-instance lock.
//
// Registered before Start; there is no lock because nothing reads or writes it
// afterwards.
func (s *Server) SetBoundAddrObserver(observe func(addr netip.AddrPort, certificate string)) {
	s.boundAddr = observe
}

// selfSignedCertDir is where roots' httpserver writes the generated pair
// (server.crt / server.key) when the operator configured no certificate and
// [Deps.CertDir] is unset.
const selfSignedCertDir = paths.DefaultCertDir

// SelfSignedCertOptions describes the generated certificate, for the listener
// and for install-ca, which trusts only exactly this certificate. It is its own CA,
// so `seed install-ca` can put the same file in the OS trust store.
func SelfSignedCertOptions() httpserver.CertOptions {
	return httpserver.CertOptions{
		CommonName: "The Seed Self-Signed",
		DNSNames:   []string{"localhost", "seed.local"},
	}
}

// startHTTPS binds roots' HTTPS listener (port fallback per #69, TLS 1.3,
// the self-signed default and the same-port plaintext 308 redirect) and serves
// srv on it until Shutdown drains it or the listener fails. It is the only
// listener: a plaintext request on the TLS port gets a redirect to https and
// nothing else. It calls onServing as soon as srv is served.
func (s *Server) startHTTPS(srv *http.Server, onServing func()) error {
	certFile := s.config.Server.CertFile
	keyFile := s.config.Server.KeyFile
	if (certFile == "") != (keyFile == "") {
		return errors.New("server.cert_file and server.key_file must be configured together")
	}

	ln, listenErr := httpserver.Listen(context.Background(), httpserver.Config{
		Addr:     net.JoinHostPort("", strconv.Itoa(s.config.Server.Port)),
		CertFile: certFile,
		KeyFile:  keyFile,
		CertDir:  s.certDir,
		Cert:     SelfSignedCertOptions(),
		Logger:   logging.GetLogger(),

		BeforeServing: s.answering,
	})
	if listenErr != nil {
		return fmt.Errorf("https server: %w", listenErr)
	}
	tcpAddr, isTCP := ln.Addr().(*net.TCPAddr)
	if !isTCP {
		_ = ln.Close()
		return fmt.Errorf("https server: listener address %s is not TCP", ln.Addr())
	}
	actualPort := tcpAddr.Port
	srv.Addr = ln.Addr().String()
	s.initPasskeys(actualPort)
	if s.boundAddr != nil {
		s.boundAddr(tcpAddr.AddrPort(), ln.Fingerprint())
	}

	logging.GetLogger().
		Info("Starting HTTPS server", "addr", srv.Addr, "tls_version", "1.3")
	s.listener.Store(ln)
	serving, err := httpserver.Start(srv, ln)
	if err != nil {
		return fmt.Errorf("https server: %w", err)
	}
	s.serving.Store(serving)
	onServing()
	if err = <-serving.Err(); err != nil {
		return fmt.Errorf("https server: %w", err)
	}
	return nil
}
