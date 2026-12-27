// Package discovery is the network-discovery kernel: it drives device
// enumeration (wired, Wi-Fi, Bluetooth), deep profiling (HTTP, SNMP, mDNS,
// port scanning), problem detection, and the metrics/delta types the API and
// enumerate sub-packages build on.
package discovery

// profiler.go holds the DeviceProfiler struct, NewDeviceProfiler, the
// Start/Stop/worker lifecycle, the QueueProfile entry point, and the
// shutdown / context helpers. The types, config, active probes (scan / HTTP
// / SNMP), name resolution, classification, and read-only accessors each
// live in sibling profiler_*.go files.

import (
	"context"
	"errors"
	"net"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/discovery/resolve"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/protocols/snmp"
)

// DeviceProfiler automatically profiles newly discovered devices.
type DeviceProfiler struct {
	config        *ProfilerConfig
	snmpCreds     SNMPCredentialProvider
	snmpCollector *SNMPCollector // For full MIB collection
	// ipAddresses walks one device's IP-MIB address table with the credential
	// that answered it; nil when nothing collects it.
	ipAddresses     func(ctx context.Context, ip string, ref snmp.CredentialRef) ([]SNMPIPAddress, error)
	netbiosResolver *resolve.NetBIOSResolver // For NetBIOS name queries
	mdnsResolver    *resolve.MDNSResolver    // For mDNS name queries
	httpClient      *http.Client
	transport       *http.Transport // Store transport for cleanup (fixes #825)
	mu              sync.RWMutex
	profiles        map[string]*DeviceProfile // key by IP
	snmpData        map[string]*SNMPFullData  // Full SNMP MIB data by IP
	resolvedNames   map[string]*ResolvedNames // Resolved names by IP
	profiling       map[string]*profilingRun  // The runs that wait or are under way, by IP
	queue           chan string               // IPs to profile
	stopCh          chan struct{}
	wg              sync.WaitGroup
	// present are the addresses where somebody is now. Nothing is asked at any other.
	present map[string]bool
	// asking ends, by endAsking, when the network may have changed.
	asking    context.Context
	endAsking context.CancelFunc
}

// profilingRun is one device being profiled. What it finds is kept only while it is the
// run for its address.
type profilingRun struct {
	started bool
}

// NewDeviceProfiler creates a new device profiler.
//
// snmpCreds resolves SNMP credentials from the vault at probe time (#2118); a
// nil provider means this deployment has no credential source and every SNMP
// probe is skipped rather than attempted unauthenticated.
func NewDeviceProfiler(cfg *ProfilerConfig, snmpCreds SNMPCredentialProvider) *DeviceProfiler {
	if cfg == nil {
		cfg = DefaultProfilerConfig()
	}

	transport := &http.Transport{
		TLSClientConfig: newProfilerTLSConfig(cfg.SkipTLSVerify),
		DialContext: (&net.Dialer{
			Timeout: cfg.Timeout,
		}).DialContext,
	}

	p := &DeviceProfiler{
		config:    cfg,
		snmpCreds: snmpCreds,
		transport: transport, // Store for cleanup (fixes #825)
		httpClient: &http.Client{
			Timeout:   cfg.Timeout,
			Transport: transport,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse // Don't follow redirects
			},
		},
		profiles:      make(map[string]*DeviceProfile),
		snmpData:      make(map[string]*SNMPFullData),
		resolvedNames: make(map[string]*ResolvedNames),
		profiling:     make(map[string]*profilingRun),
		queue:         make(chan string, profilerQueueSize),
	}

	p.asking, p.endAsking = context.WithCancel(context.Background())

	// The collector is built whenever a credential source exists. Whether that
	// source currently holds any credential is a question for probe time, not
	// startup: the vault is a database the operator writes to while the daemon
	// runs, and the old startup-time count meant a credential added afterwards
	// was never used until a restart.
	if cfg.EnableSNMPCollection && snmpCreds != nil {
		mibConfig := SNMPMIBSelection{
			System:      true,
			Interfaces:  true,
			IPAddresses: true,
			Bridge:      true,
			VLAN:        true,
			LLDP:        true,
			Routing:     true,
		}
		if cfg.SNMPMIBs != nil {
			mibConfig = *cfg.SNMPMIBs
		}
		p.snmpCollector = NewSNMPCollector(snmpCreds, mibConfig)
		if mibConfig.IPAddresses {
			p.ipAddresses = p.snmpCollector.CollectIPAddresses
		}
		logging.GetLogger().Info("SNMP collector initialized for automatic MIB polling")
	}

	// Initialize name resolvers if enabled
	if cfg.EnableNameResolution {
		if cfg.ResolveNetBIOS {
			p.netbiosResolver = resolve.NewNetBIOSResolver()
		}
		if cfg.ResolveMDNS {
			p.mdnsResolver = resolve.NewMDNSResolver()
		}
		logging.GetLogger().Info("Name resolution initialized",
			"dns", cfg.ResolveDNS,
			"netbios", cfg.ResolveNetBIOS,
			"mdns", cfg.ResolveMDNS)
	}

	return p
}

// Start begins the profiler worker pool.
func (p *DeviceProfiler) Start() {
	p.mu.Lock()
	if p.stopCh != nil {
		p.mu.Unlock()
		return // Already running
	}
	p.stopCh = make(chan struct{})

	// Add to WaitGroup before unlocking to prevent race with Stop()
	p.wg.Add(p.config.MaxConcurrent)
	p.mu.Unlock()

	// Start worker goroutines
	for range p.config.MaxConcurrent {
		go p.worker()
	}

	logging.GetLogger().Info("Device profiler started", "workers", p.config.MaxConcurrent)
}

// Stop stops the profiler.
func (p *DeviceProfiler) Stop() {
	p.mu.Lock()
	if p.stopCh == nil {
		p.mu.Unlock()
		return
	}
	close(p.stopCh)
	p.stopCh = nil
	p.mu.Unlock()

	p.wg.Wait()

	// Close idle connections to prevent resource leak (fixes #825)
	if p.transport != nil {
		p.transport.CloseIdleConnections()
	}

	logging.GetLogger().Info("Device profiler stopped")
}

// worker processes profile requests from the queue.
// Fixes #981: Added nil check and defensive handling for stopCh.
func (p *DeviceProfiler) worker() {
	defer p.wg.Done()

	// Capture stopCh locally to avoid race with Stop() setting it to nil
	p.mu.Lock()
	stopCh := p.stopCh
	queue := p.queue
	p.mu.Unlock()

	// Fixes #981: If stopCh is nil, worker should exit immediately
	if stopCh == nil {
		return
	}

	for {
		select {
		case <-stopCh:
			return
		case ip, ok := <-queue:
			// Fixes #981: Handle queue close (ok=false means channel closed)
			if !ok {
				return
			}
			p.profileDevice(ip)
		}
	}
}

// QueueProfile adds an IP to the profiling queue.
// Fixes #888: Returns error to distinguish between skip reasons.
// Fixes #930: Check if profiler is started before accepting queue items.
func (p *DeviceProfiler) QueueProfile(ip string) error {
	if !p.config.Enabled {
		logging.GetLogger().Debug("QueueProfile skipped - profiler disabled", "ip", ip)
		return errors.New("profiler disabled")
	}
	if ip == "" {
		return errors.New("empty IP address")
	}

	p.mu.Lock()
	// Fixes #930: Check if profiler is started
	if p.stopCh == nil {
		p.mu.Unlock()
		logging.GetLogger().Debug("QueueProfile skipped - profiler not started", "ip", ip)
		return errors.New("profiler not started")
	}
	// Skip if already profiled or in progress
	if _, exists := p.profiles[ip]; exists {
		p.mu.Unlock()
		logging.GetLogger().Debug("QueueProfile skipped - already profiled", "ip", ip)
		return nil // Not an error, just already done
	}
	if p.profiling[ip] != nil {
		p.mu.Unlock()
		logging.GetLogger().Debug("QueueProfile skipped - in progress", "ip", ip)
		return nil // Not an error, already in progress
	}
	if !p.present[ip] {
		p.mu.Unlock()
		return errors.New("nobody was heard at the address")
	}
	p.profiling[ip] = &profilingRun{}
	p.mu.Unlock()

	select {
	case p.queue <- ip:
		logging.GetLogger().Info("Queued device for profiling", "ip", ip)
		return nil
	default:
		// Queue full, skip (fixes #888)
		p.mu.Lock()
		delete(p.profiling, ip)
		p.mu.Unlock()
		logging.GetLogger().Warn("Profile queue full, skipped", "ip", ip)
		return errors.New("profile queue full")
	}
}

// ReprofileSNMPSilent forgets the profile of every device SNMP has not answered
// and queues it again, returning how many were queued. QueueProfile skips a
// profiled device, so a device profiled before a credential was saved would
// otherwise never be asked with it (seed#2692). One the queue cannot take now
// has no profile left, so the next sweep queues it.
func (p *DeviceProfiler) ReprofileSNMPSilent() int {
	p.mu.Lock()
	var silent []string
	for ip, profile := range p.profiles {
		// The collector keeps a record for a device that did not answer
		// too, holding only its errors; System is what an answer sets.
		if data := p.snmpData[ip]; profile.SNMPInfo == nil && (data == nil || data.System == nil) {
			delete(p.profiles, ip)
			silent = append(silent, ip)
		}
	}
	p.mu.Unlock()

	queued := 0
	for _, ip := range silent {
		if p.QueueProfile(ip) == nil {
			queued++
		}
	}
	return queued
}

// Forget drops everything known by address. After a change of network, an address may
// belong to another device.
func (p *DeviceProfiler) Forget() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.endRuns()
	p.profiles = make(map[string]*DeviceProfile)
	p.snmpData = make(map[string]*SNMPFullData)
	p.resolvedNames = make(map[string]*ResolvedNames)
	p.forgetLookups()
}

// ForgetAddress drops what is known by ip, as another device has the address now.
func (p *DeviceProfiler) ForgetAddress(ip string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.profiling, ip)
	delete(p.profiles, ip)
	delete(p.snmpData, ip)
	delete(p.resolvedNames, ip)
	p.forgetLookups()
}

// SetPresent says at which addresses somebody is now. Nothing is asked at any
// other.
func (p *DeviceProfiler) SetPresent(present map[string]bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.present = present
}

// Pause ends every run and asks nothing until SetPresent, as the computer may be on
// another network now.
func (p *DeviceProfiler) Pause() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.present = nil
	p.endRuns()
}

// AskAll runs step with those of the addresses where somebody is now, if there are any.
// Its context ends when the computer may be on another network. Whoever asks a device by
// its address goes through this or Ask. A nil profiler knows of nobody.
func (p *DeviceProfiler) AskAll(ctx context.Context, ips []string, step func(context.Context, []string)) {
	if p == nil {
		return
	}
	p.mu.RLock()
	asking := p.asking
	ips = slices.DeleteFunc(slices.Clone(ips), func(ip string) bool { return !p.present[ip] })
	p.mu.RUnlock()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(asking, cancel)()
	if len(ips) > 0 {
		step(ctx, ips)
	}
}

// Ask is AskAll for one address. It reports whether step ran to its end, so that what it
// found counts.
func (p *DeviceProfiler) Ask(ctx context.Context, ip string, step func(context.Context)) bool {
	done := false
	p.AskAll(ctx, []string{ip}, func(ctx context.Context, _ []string) {
		step(ctx)
		done = ctx.Err() == nil
	})
	return done
}

// endRuns ends what is being asked and drops the queue. Must be called with mu held.
func (p *DeviceProfiler) endRuns() {
	p.endAsking()
	p.asking, p.endAsking = context.WithCancel(context.Background())
	p.profiling = make(map[string]*profilingRun)
}

// forgetLookups replaces the name resolvers, as a lookup under way still writes to the
// cache of the one it uses. Must be called with mu held.
func (p *DeviceProfiler) forgetLookups() {
	if p.netbiosResolver != nil {
		p.netbiosResolver = resolve.NewNetBIOSResolver()
	}
	if p.mdnsResolver != nil {
		p.mdnsResolver = resolve.NewMDNSResolver()
	}
}

// begin starts the run that waits for ip. There is none if the address was forgotten
// after it was queued.
func (p *DeviceProfiler) begin(ip string) (*profilingRun, context.Context) {
	p.mu.Lock()
	defer p.mu.Unlock()
	run := p.profiling[ip]
	if run == nil || run.started {
		return nil, nil
	}
	if !p.present[ip] {
		delete(p.profiling, ip)
		return nil, nil
	}
	run.started = true
	return run, p.asking
}

// keep runs store under the lock if run is still the one for ip.
func (p *DeviceProfiler) keep(run *profilingRun, ip string, store func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.profiling[ip] == run {
		store()
	}
}

// checkShutdown checks if the profiler is shutting down.
// Returns the stopCh if active, or nil if shutdown is in progress/complete.
func (p *DeviceProfiler) checkShutdown() chan struct{} {
	p.mu.RLock()
	stopCh := p.stopCh
	p.mu.RUnlock()

	if stopCh == nil {
		return nil
	}

	select {
	case <-stopCh:
		return nil
	default:
		return stopCh
	}
}

// createProfilingContext creates a context for profiling that respects shutdown signals.
// Returns the context, a cancel function, and a cleanup function that must be called when done.
func (p *DeviceProfiler) createProfilingContext(
	asking context.Context, stopCh chan struct{},
) (context.Context, context.CancelFunc, func()) {
	ctx, cancel := context.WithTimeout(asking, profilerDefaultTimeoutS*time.Second)

	// Create cancellable context that respects shutdown (fixes #828)
	ctx, cancelWithShutdown := context.WithCancel(ctx)
	go func() {
		select {
		case <-stopCh:
			cancelWithShutdown()
		case <-ctx.Done():
		}
	}()

	cleanup := func() {
		cancelWithShutdown()
		cancel()
	}

	return ctx, cancelWithShutdown, cleanup
}
