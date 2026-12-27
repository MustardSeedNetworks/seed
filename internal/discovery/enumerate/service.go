package enumerate

// Discovery service coordinates all discovery methods (ARP, NDP, LLDP, CDP, EDP, ICMP, profiling)
// with direct settings configuration. Manages orchestration, timing, and aggregation of discovery results.

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// errDiscoveryUnavailable is returned when a caller asks the service for
// something that needs the device-discovery subsystem and it is not running.
var errDiscoveryUnavailable = errors.New("device discovery is not available")

// ipMIBRefreshTimeout bounds the IP-MIB refresh each sweep runs before its
// observer, the same budget the observer gets.
const ipMIBRefreshTimeout = 30 * time.Second

// Service is the unified discovery orchestrator that applies direct
// configuration settings to control which discovery methods are active.
type Service struct {
	cfg             *config.Config
	deviceDiscovery *DeviceDiscovery
	profiler        *DeviceProfiler

	// Runtime state
	mu           sync.RWMutex
	running      bool
	rescanTicker *time.Ticker
	stopCh       chan struct{}
	// retry sweeps again, after retryWait if none has ended yet on this network, or once
	// the devices can be told that the last one left in doubt.
	retry     *time.Timer
	retryWait time.Duration

	// scanFunc performs a sweep. Nil means Scan; the seam exists so the
	// background triggers can be observed without touching the network.
	scanFunc func(context.Context) error

	// sweepObserver is called with the devices after each completed sweep, so
	// a consumer can derive something from the sweep's own result without a
	// timer of its own. Nil is a no-op. Set once at composition time.
	sweepObserver func(context.Context, []*DiscoveredDevice)

	// Metrics tracking
	metrics       *Metrics
	previousScan  []*DiscoveredDevice // For delta computation
	lastDelta     *ScanDelta
	lastDeltaTime time.Time
}

// ServiceStatus represents the current state of the discovery service.
type ServiceStatus struct {
	Running       bool            `json:"running"`
	Scanning      bool            `json:"scanning"`
	DeviceCount   int             `json:"deviceCount"`
	LastScan      time.Time       `json:"lastScan"`
	Subnet        string          `json:"subnet"`  // Primary subnet (for backwards compatibility)
	Subnets       []string        `json:"subnets"` // All subnets being scanned (I3)
	LocalIP       string          `json:"localIP"`
	Interface     string          `json:"interface"`
	ActiveMethods []string        `json:"activeMethods"`
	SNMPProbe     SNMPProbeReport `json:"snmpProbe"` // The last sweep's SNMP probe of silent addresses
	SweepCoverage []SweepCoverage `json:"sweepCoverage"`
	// The last sweep could not use this computer's ARP table.
	NeighbourTableUnreadable bool `json:"neighbourTableUnreadable"`
	// ScanLimitMs is the operator's limit for a scan; 0 lets Seed work it out.
	ScanLimitMs     int64            `json:"scanLimitMs"`
	RescanInterval  time.Duration    `json:"rescanInterval"`
	ProfilingStatus *ProfilingStatus `json:"profilingStatus,omitempty"` // Detailed profiling state

	// Metrics and health
	Metrics           *Metrics           `json:"metrics,omitempty"`
	LastDelta         *ScanDelta         `json:"lastDelta,omitempty"`
	DegradationStatus *DegradationStatus `json:"degradationStatus,omitempty"`
}

// NewService creates a new unified discovery service over registry, the one
// device registry the process has: the service's sweeps fill it and the API
// lists it, so a target network set on it is one the rescan sweeps (seed#2831).
// If profiler is nil, a new DeviceProfiler is created internally.
// If profiler is provided, it will be shared (e.g., with Pipeline).
func NewService(cfg *config.Config, registry *DeviceDiscovery, profiler *DeviceProfiler) *Service {
	// A Service built without a profiler has no SNMP credential source: the
	// vault is reached through the composition root, which always supplies the
	// shared profiler. This fallback exists for callers that do not do SNMP at
	// all, and it probes none rather than falling back to file-config
	// communities (#2118).
	if profiler == nil {
		profiler = discovery.NewDeviceProfiler(discovery.DefaultProfilerConfig(), nil)
	}
	s := &Service{
		cfg:             cfg,
		deviceDiscovery: registry,
		profiler:        profiler,
		metrics:         discovery.NewMetrics(),
	}
	s.applyPortScanPolicy()
	if registry != nil {
		registry.setProfiler(profiler)
		registry.SetScanLimit(func() time.Duration { return cfg.NetworkDiscovery.ScanTimeout })
	}
	return s
}

// applyPortScanPolicy points the profiler's per-device TCP scan at the
// operator's port-scan setting (seed#2926). The quick list always runs, because
// it is what classifies a bare address on the first sweep (seed#2674); turning
// port scanning on widens it with the preset's ports or the custom list.
func (s *Service) applyPortScanPolicy() {
	_, _, timing := s.profiler.ScanConfigSnapshot()
	portScan := s.cfg.NetworkDiscovery.Options.PortScan
	if !portScan.Enabled {
		s.profiler.UpdateScanConfig(discovery.PortScanQuick, nil, timing)
		return
	}
	ports := slices.Concat(discovery.GetQuickPorts(), portScan.EffectivePorts())
	slices.Sort(ports)
	s.profiler.UpdateScanConfig(discovery.PortScanCustom, slices.Compact(ports), timing)
}

// GetProfiler returns the shared DeviceProfiler instance.
func (s *Service) GetProfiler() *DeviceProfiler {
	return s.profiler
}

// Start begins the discovery service based on the configured options.
func (s *Service) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.running {
		return nil
	}

	s.stopCh = make(chan struct{})
	opts := &s.cfg.NetworkDiscovery.Options

	logging.GetLogger().Info("Starting discovery service", "methods", s.getActiveMethods())

	// Apply discovery settings
	if err := s.applyOptions(opts); err != nil {
		return err
	}

	s.running = true

	// Start the profiler
	s.profiler.Start()

	// Start background rescan loop if configured
	rescanInterval := s.cfg.NetworkDiscovery.Timing.RescanInterval
	if rescanInterval > 0 && s.shouldDoActiveScanLocked() {
		s.rescanTicker = time.NewTicker(rescanInterval)
		go s.rescanLoop()
	}

	// Sweep at once rather than waiting for the first tick, so GetStatus()
	// reports a subnet and the pages have devices on them straight away.
	if s.shouldDoActiveScanLocked() {
		s.triggerScanLocked("startup", s.Scan)
	}

	return nil
}

// Stop stops the discovery service.
func (s *Service) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.running {
		return
	}

	if s.stopCh != nil {
		close(s.stopCh)
	}

	if s.rescanTicker != nil {
		s.rescanTicker.Stop()
		s.rescanTicker = nil
	}
	s.endRetryLocked()

	s.deviceDiscovery.Stop()
	s.profiler.Stop()
	s.running = false
	logging.GetLogger().Info("Discovery service stopped")
}

// applyOptions configures discovery methods based on the direct settings.
// Must be called with s.mu held.
func (s *Service) applyOptions(opts *config.DiscoveryOptions) error {
	// Start passive listeners if any passive protocols are enabled
	passiveEnabled := opts.PassiveProtocols.LLDP || opts.PassiveProtocols.CDP ||
		opts.PassiveProtocols.EDP || opts.PassiveProtocols.NDP
	if passiveEnabled {
		if err := s.deviceDiscovery.Start(); err != nil {
			return err
		}
	}

	s.deviceDiscovery.setPassiveOnly(!s.shouldDoActiveScanLocked())

	// Configure target networks if any active scanning is enabled
	if opts.ARPScan || opts.ICMPScan || opts.PortScan.Enabled {
		cidrs := make([]string, 0)
		for _, subnet := range s.cfg.NetworkDiscovery.TargetNetworks {
			if subnet.Enabled && subnet.CIDR != "" {
				cidrs = append(cidrs, subnet.CIDR)
			}
		}
		if err := s.deviceDiscovery.SetTargetNetworks(cidrs); err != nil {
			logging.GetLogger().Warn("Failed to set target networks", "error", err)
		}
	}

	return nil
}

// shouldDoActiveScan returns true if any active scanning methods are enabled.
// Takes s.mu.RLock; do not call from contexts already holding s.mu (Go's
// RWMutex is not reentrant). For locked callers, use shouldDoActiveScanLocked.
func (s *Service) shouldDoActiveScan() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.shouldDoActiveScanLocked()
}

// shouldDoActiveScanLocked is the no-lock variant — the caller must already
// hold s.mu (read or write). Used from Start/Reload which hold s.mu.Lock.
func (s *Service) shouldDoActiveScanLocked() bool {
	opts := s.cfg.NetworkDiscovery.Options
	return opts.ARPScan || opts.ICMPScan || opts.PortScan.Enabled
}

// rescanLoop periodically triggers network scans based on RescanInterval.
// Both the ticker and stopCh are captured up front so a future Reload that
// reassigns s.stopCh or s.rescanTicker doesn't race this goroutine.
func (s *Service) rescanLoop() {
	s.mu.RLock()
	ticker := s.rescanTicker
	stopCh := s.stopCh
	s.mu.RUnlock()

	if ticker == nil {
		return
	}

	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
			logging.GetLogger().Debug("Discovery: starting scheduled rescan")
			if err := s.Scan(context.Background()); err != nil {
				logging.GetLogger().Log(context.Background(), ScanFailureLevel(err),
					"Discovery: scheduled rescan failed", "error", err)
			}
		}
	}
}

// Rescan scans the network that the interface leads to now. A scan that is running
// starts over, as it began on the one before.
func (s *Service) Rescan(ctx context.Context) error {
	startsOver := s.deviceDiscovery.StartOver()
	s.mu.Lock()
	s.endRetryLocked()
	if startsOver {
		s.retryLaterLocked() // whoever began the scan gets its error
	}
	s.mu.Unlock()
	if startsOver {
		return nil
	}
	return s.scanWith(ctx, s.deviceDiscovery.ScanAfterLinkUp)
}

// LinkDown sends nothing until LinkUp, as the interface has lost its link. change is that of
// the event; an older one than the last is ignored.
func (s *Service) LinkDown(iface string, change uint64) {
	s.deviceDiscovery.setLink(iface, false, change)
}

// LinkUp is Rescan for an interface whose link has come up, or that may lead to another
// network for another reason. change is as for LinkDown.
func (s *Service) LinkUp(ctx context.Context, iface string, change uint64) error {
	if !s.deviceDiscovery.setLink(iface, true, change) {
		return nil
	}
	return s.Rescan(ctx)
}

// firstRetry is how long after a sweep that failed the next one begins, if nobody knows
// yet who is on this network.
const firstRetry = 5 * time.Second

// longestRetry is the longest wait without a rescan interval.
const longestRetry = time.Minute

// retryLaterLocked sweeps again after a wait, which grows each time, if no sweep has ended
// yet on this network. Until one has, nothing is asked. Must be called with mu held.
func (s *Service) retryLaterLocked() {
	if !s.running || s.retry != nil || !s.shouldDoActiveScanLocked() || !s.deviceDiscovery.awaitsSweep() {
		return
	}
	longest := cmp.Or(s.cfg.NetworkDiscovery.Timing.RescanInterval, longestRetry)
	s.retryWait = min(max(s.retryWait+s.retryWait, firstRetry), longest)
	s.sweepLaterLocked(s.retryWait, s.deviceDiscovery.awaitsSweep)
}

// sweepLaterLocked sweeps after wait if it is still due then. No other may be waiting.
// Must be called with mu held.
func (s *Service) sweepLaterLocked(wait time.Duration, due func() bool) {
	var retry *time.Timer
	retry = time.AfterFunc(wait, func() {
		s.mu.Lock()
		current := s.retry == retry
		if current {
			s.retry = nil
		}
		s.mu.Unlock()
		if !current || !due() {
			return
		}
		if err := s.Scan(context.Background()); err != nil {
			logging.GetLogger().Debug("Discovery: the extra sweep failed", "error", err)
		}
	})
	s.retry = retry
}

// endRetryLocked drops the sweep that waits, and the next wait is a short one again. Must
// be called with mu held.
func (s *Service) endRetryLocked() {
	if s.retry != nil {
		s.retry.Stop()
		s.retry = nil
	}
	s.retryWait = 0
}

// Scan performs an active network scan (if enabled in options).
// Returns ErrScanInProgress if a scan is already running.
func (s *Service) Scan(ctx context.Context) error {
	return s.scanWith(ctx, s.deviceDiscovery.Scan)
}

func (s *Service) scanWith(ctx context.Context, scan func(context.Context) error) error {
	s.mu.RLock()
	running := s.running
	s.mu.RUnlock()

	if !running {
		return nil
	}

	if !s.shouldDoActiveScan() {
		logging.GetLogger().DebugContext(ctx, "Discovery: active scanning disabled in options")
		return nil
	}

	scanStart := time.Now()

	if err := scan(ctx); err != nil {
		s.mu.Lock()
		s.retryLaterLocked()
		s.mu.Unlock()
		// ErrScanInProgress is not a failure - just means scan was already running
		if errors.Is(err, ErrScanInProgress) {
			logging.GetLogger().DebugContext(ctx, "Discovery: scan skipped - already in progress")
			return err // Return error so callers know it was skipped
		}
		if _, refused := errors.AsType[refusedError](err); refused {
			return err
		}
		s.mu.Lock()
		s.metrics.RecordError("arp") // Record as ARP error (primary scan method)
		s.mu.Unlock()
		return err
	}

	// Update metrics and compute delta
	s.mu.Lock()
	if !s.running { // stopped while the sweep ran
		s.mu.Unlock()
		return nil
	}
	if s.deviceDiscovery.awaitsSweep() {
		s.retryLaterLocked() // cancelled while it was to start over
	} else {
		s.endRetryLocked()
		if wait, doubt := s.deviceDiscovery.arpScanner.doubtEnds(); doubt {
			s.sweepLaterLocked(wait, func() bool { return true })
		}
	}
	devices := s.deviceDiscovery.GetDevices()
	s.metrics.UpdateFromDevices(devices)
	s.metrics.LastScanStart = scanStart
	s.metrics.LastScanDuration = time.Since(scanStart)

	// Compute delta from previous scan
	if s.previousScan != nil {
		s.lastDelta = discovery.ComputeDelta(s.previousScan, devices)
		s.lastDeltaTime = time.Now()

		if len(s.lastDelta.NewDevices) > 0 || len(s.lastDelta.RemovedDevices) > 0 {
			logging.GetLogger().InfoContext(ctx, "Discovery scan delta",
				"new", len(s.lastDelta.NewDevices),
				"updated", len(s.lastDelta.UpdatedDevices),
				"removed", len(s.lastDelta.RemovedDevices))
		}
	}
	// Store copy for next delta computation
	s.previousScan = make([]*DiscoveredDevice, len(devices))
	copy(s.previousScan, devices)
	s.mu.Unlock()

	// Queue all discovered devices for profiling (port scan, SNMP, HTTP detection)
	s.queueDevicesForProfiling()

	// Profiled devices are not profiled again, so their interface addresses
	// are re-read here for the observer's bad-mask check. The sweep has
	// usually spent its own deadline by now (seed#3540).
	refreshCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), ipMIBRefreshTimeout)
	s.profiler.RefreshIPAddresses(refreshCtx)
	cancel()

	// Fresh copies, enriched: the registry copies above carry no SNMP data,
	// which is all the observer's readers use (seed#2695, seed#2692), and
	// enriching those in place would change the snapshot the next delta is
	// computed against.
	s.notifySweep(ctx, s.GetDevices())

	return nil
}

// SetSweepObserver registers the observer called after each completed sweep.
func (s *Service) SetSweepObserver(observe func(context.Context, []*DiscoveredDevice)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweepObserver = observe
}

// notifySweep hands the sweep's devices to the observer, outside s.mu so the
// observer may call back into the service.
//
// Profiling is queued rather than awaited above, so a device found by THIS
// sweep carries no SNMP data yet: an observer reading it sees what the previous
// round profiled. That is why the observer is driven by the rescan interval
// rather than run once — it converges a cycle behind discovery, not never.
func (s *Service) notifySweep(ctx context.Context, devices []*DiscoveredDevice) {
	s.mu.RLock()
	observe := s.sweepObserver
	s.mu.RUnlock()

	if observe != nil {
		observe(ctx, devices)
	}
}

// queueDevicesForProfiling queues all discovered devices for profiling.
func (s *Service) queueDevicesForProfiling() {
	devices := s.deviceDiscovery.GetDevices()
	queued := 0
	for _, device := range devices {
		if s.deviceDiscovery.HasAddress(device) && s.profiler.GetProfile(device.IP) == nil &&
			!s.profiler.IsProfiling(device.IP) {
			_ = s.profiler.QueueProfile(device.IP)
			queued++
		}
	}
	if queued > 0 {
		logging.GetLogger().Info("Queued devices for profiling after scan", "count", queued)
	}
}

// Reload reapplies discovery options from config at runtime.
func (s *Service) Reload() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	wasRunning := s.running

	// Stop current operations
	if wasRunning {
		// Close old stopCh to terminate existing rescanLoop goroutine (fixes #817)
		if s.stopCh != nil {
			close(s.stopCh)
		}
		if s.rescanTicker != nil {
			s.rescanTicker.Stop()
			s.rescanTicker = nil
		}
		s.endRetryLocked()
		s.deviceDiscovery.Stop()
	}

	opts := &s.cfg.NetworkDiscovery.Options
	logging.GetLogger().Info("Discovery: reloading options", "methods", s.getActiveMethods())
	s.applyPortScanPolicy()

	if wasRunning {
		// Create new stopCh for the new rescanLoop goroutine
		s.stopCh = make(chan struct{})

		if err := s.applyOptions(opts); err != nil {
			return err
		}

		// Restart rescan ticker if needed
		rescanInterval := s.cfg.NetworkDiscovery.Timing.RescanInterval
		if rescanInterval > 0 && s.shouldDoActiveScanLocked() {
			s.rescanTicker = time.NewTicker(rescanInterval)
			go s.rescanLoop()
		}
		s.retryLaterLocked()
	}

	return nil
}

// SetInterface changes the monitored network interface and sweeps it. Without
// the sweep a host moved from Ethernet to Wi-Fi kept showing the old subnet's
// devices until the rescan timer came round (seed#2674).
func (s *Service) SetInterface(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.deviceDiscovery.SetInterface(name); err != nil {
		return err
	}

	if s.running && s.shouldDoActiveScanLocked() {
		s.triggerScanLocked("interface change", s.Rescan)
	}

	return nil
}

// triggerScanLocked sweeps in the background. The caller holds s.mu, which the
// sweep itself takes, so it cannot run inline.
func (s *Service) triggerScanLocked(reason string, scan func(context.Context) error) {
	if s.scanFunc != nil {
		scan = s.scanFunc
	}

	go func() {
		logging.GetLogger().Info("Triggering discovery scan", "reason", reason)
		if err := scan(context.Background()); err != nil {
			logging.GetLogger().Warn("Discovery scan failed", "reason", reason, "error", err)
		}
	}()
}

// GetDevices returns all discovered devices with their profiles attached.
func (s *Service) GetDevices() []*DiscoveredDevice {
	return s.Enrich(s.deviceDiscovery.GetDevices())
}

// Enrich attaches what the shared profiler holds for each device — profile,
// SNMP MIB data, resolved names — and queues any it has not profiled yet. A
// device straight out of a DeviceDiscovery registry carries none of it, so any
// reader of SNMP data (the target-network learner, target promotion) has to go
// through here. The devices are modified in place and returned.
//
//nolint:gocognit // Complex enrichment logic; keep centralized for correctness.
func (s *Service) Enrich(devices []*DiscoveredDevice) []*DiscoveredDevice {
	// Attach profiles, SNMP data, resolved names, and queue profiling for unprofiled devices
	outside := s.deviceDiscovery.arpScanner.outsideScan()
	for _, device := range devices {
		if !s.deviceDiscovery.HasAddress(device) {
			continue
		}
		device.OutsideScan = outside(device.IP)

		if profile := s.profiler.GetProfile(device.IP); profile != nil {
			device.Profile = profile
		} else if !s.profiler.IsProfiling(device.IP) {
			// Queue for profiling
			_ = s.profiler.QueueProfile(device.IP)
		}
		// Attach full SNMP MIB data if available
		if snmpData := s.profiler.GetSNMPData(device.IP); snmpData != nil {
			device.SNMPData = snmpData
		}
		// Attach resolved names if available (DNS, NetBIOS, mDNS)
		if names := s.profiler.GetResolvedNames(device.IP); names != nil {
			if names.Hostname != "" && device.Hostname == "" {
				device.Hostname = names.Hostname
			}
			if names.NetBIOSName != "" && device.NetBIOSName == "" {
				device.NetBIOSName = names.NetBIOSName
			}
			if names.MDNSName != "" && device.MDNSName == "" {
				device.MDNSName = names.MDNSName
			}
			// Update display name if we got new names
			device.DisplayName = device.ComputeDisplayName()
		}
		// Infer Wake-on-LAN capability if not already set
		if device.WoLCapable == nil && device.Profile != nil {
			device.WoLCapable = InferWoLCapability(device)
			if device.WoLStatus == "" {
				device.WoLStatus = WoLStatusUntested
			}
		}
	}

	return devices
}

// GetDevice returns a specific device by MAC address.
func (s *Service) GetDevice(mac string) *DiscoveredDevice {
	return s.deviceDiscovery.GetDevice(mac)
}

// GetDeviceByIP returns a device by IP address.
func (s *Service) GetDeviceByIP(ip string) *DiscoveredDevice {
	return s.deviceDiscovery.GetDeviceByIP(ip)
}

// GetNeighbors returns all discovered protocol neighbors (LLDP, CDP, EDP).
func (s *Service) GetNeighbors() []*Neighbor {
	return s.deviceDiscovery.protoManager.GetNeighbors()
}

// GetStatus returns the current status of the discovery service.
func (s *Service) GetStatus() *ServiceStatus {
	s.mu.RLock()
	running := s.running
	rescanInterval := s.cfg.NetworkDiscovery.Timing.RescanInterval
	metrics := s.metrics
	lastDelta := s.lastDelta
	s.mu.RUnlock()

	deviceStatus := s.deviceDiscovery.GetStatus()

	// Collect all subnets (primary + additional) for I3
	subnets := []string{}
	if deviceStatus.Subnet != "" {
		subnets = append(subnets, deviceStatus.Subnet)
	}
	subnets = append(subnets, s.deviceDiscovery.GetTargetNetworks()...)

	status := &ServiceStatus{
		Running:        running,
		Scanning:       deviceStatus.Scanning,
		DeviceCount:    deviceStatus.DeviceCount,
		LastScan:       deviceStatus.LastScan,
		Subnet:         deviceStatus.Subnet,
		Subnets:        subnets,
		LocalIP:        deviceStatus.LocalIP,
		Interface:      deviceStatus.Interface,
		RescanInterval: rescanInterval,
		ActiveMethods:  s.getActiveMethods(),
		SNMPProbe:      s.deviceDiscovery.LastSNMPProbe(),
		SweepCoverage:  s.deviceDiscovery.LastSweepCoverage(),

		NeighbourTableUnreadable: s.deviceDiscovery.NeighbourTableUnreadable(),
		ScanLimitMs:              s.cfg.NetworkDiscovery.ScanTimeout.Milliseconds(),
	}

	// Add profiling status
	if s.profiler != nil {
		status.ProfilingStatus = s.profiler.GetProfilingStatus()
	}

	// Add metrics and health status
	if metrics != nil {
		status.Metrics = metrics.Clone()
		status.DegradationStatus = metrics.GetDegradationStatus()
	}
	if lastDelta != nil {
		status.LastDelta = lastDelta
	}

	return status
}

// getActiveMethods returns a list of currently active discovery methods.
// pingSweepAvailable reports whether the last sweep managed to open an ICMP
// socket. A Service with no collector has not swept anything either.
func (s *Service) pingSweepAvailable() bool {
	if s.deviceDiscovery == nil {
		return false
	}
	return s.deviceDiscovery.PingSweepUnavailable() == ""
}

func (s *Service) getActiveMethods() []string {
	opts := s.cfg.NetworkDiscovery.Options
	methods := []string{}

	// Passive protocols
	if opts.PassiveProtocols.LLDP {
		methods = append(methods, "lldp")
	}
	if opts.PassiveProtocols.CDP {
		methods = append(methods, "cdp")
	}
	if opts.PassiveProtocols.EDP {
		methods = append(methods, "edp")
	}
	if opts.PassiveProtocols.NDP {
		methods = append(methods, "ndp")
	}

	// Active scanning methods
	if opts.ARPScan {
		methods = append(methods, "arp")
	}
	// Configuration alone is not evidence: where the last sweep could not open
	// an ICMP socket it reached no host and no target network, so reporting the
	// method as active would tell the operator the opposite of what happened
	// (seed#2629).
	if opts.ICMPScan && s.pingSweepAvailable() {
		methods = append(methods, "icmp")
	}
	if opts.PortScan.Enabled {
		methods = append(methods, "port_scan")
	}
	if opts.Traceroute {
		methods = append(methods, "traceroute")
	}
	if opts.SNMPQuery {
		methods = append(methods, "snmp")
	}

	return methods
}

// IsRunning returns whether the service is currently running.
func (s *Service) IsRunning() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.running
}

// GetOptions returns the current discovery options.
func (s *Service) GetOptions() config.DiscoveryOptions {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.NetworkDiscovery.Options
}

// ClearDevices removes all discovered devices and profiles from memory.
func (s *Service) ClearDevices() {
	s.deviceDiscovery.ClearDevices()
	s.profiler.Forget()
}

// DeviceDiscovery returns the underlying DeviceDiscovery for direct access if needed.
func (s *Service) DeviceDiscovery() *DeviceDiscovery {
	return s.deviceDiscovery
}

// Error represents a discovery-specific error with categorization.
type Error struct {
	Phase   string // Which phase/operation failed
	Message string // Human-readable message
	Code    string // Machine-readable error code
	Cause   error  // Underlying error
}

func (e *Error) Error() string {
	if e.Cause != nil {
		return e.Message + ": " + e.Cause.Error()
	}
	return e.Message
}

func (e *Error) Unwrap() error {
	return e.Cause
}

// ReadNeighbourCache returns this device's own neighbour cache (#328).
//
// Distinct from GET /api/v1/topology/arp, which serves SNMP-harvested bindings
// from remote nodes. This is what the box in front of the operator can see.
func (s *Service) ReadNeighbourCache() ([]*ARPEntry, error) {
	if s.deviceDiscovery == nil {
		return nil, errDiscoveryUnavailable
	}

	return s.deviceDiscovery.ReadNeighbourCache()
}
