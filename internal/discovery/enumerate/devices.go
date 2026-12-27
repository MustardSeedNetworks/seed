package enumerate

// Package discovery aggregates device information discovered through various
// protocols (ARP, NDP, LLDP, CDP, EDP, mDNS, and ICMP ping) and maintains a
// synchronized view of all discovered devices and their protocol-specific
// metadata.
//
// devices.go holds the DeviceDiscovery struct, NewDeviceDiscovery /
// NewDeviceDiscoveryWithOUI, the Start/Stop lifecycle, the OUI file load and refresh,
// interface / subnet configuration, accessors that copy devices out
// (GetDevices/GetDevice/GetDeviceByIP/Count/IsScanning/LastScan/GetStatus),
// the NetBIOS / mDNS active resolution methods, and ClearDevices /
// SetNameResolution / GetOUIDatabase. The DiscoveredDevice type + its sub-
// types live in devices_types.go; the scan + merge + dedupe logic lives in
// devices_scan.go; the deep-copy helpers live in devices_copy.go.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/capture"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/discovery/resolve"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// holder is the device that the ARP table names for an address.
type holder struct {
	mac    string
	since  time.Time // When it took the address over; zero for the first
	change int       // Of DeviceDiscovery.changes, when it took the address over
}

// DeviceDiscovery aggregates device discovery from all sources.
type DeviceDiscovery struct {
	interfaceName string
	// addressesSince is when the computer came to this network: who was heard before had
	// an address of another one. Zero for the first network.
	addressesSince  time.Time
	place           discovery.DeviceNetwork // Of the last sweep that could tell
	here            discovery.DeviceNetwork // See Here
	hereSince       time.Time               // The interface has not left that network since
	sweptHere       discovery.DeviceNetwork // here when the last sweep ended
	gatewayMissed   int                     // Sweeps in a row since the gateway of here was heard
	gatewaySeen     net.IP                  // The gateway when locate last looked
	gatewayAsked    time.Time               // When locate last asked it
	onHere          func()                  // Runs whenever here may have changed; may be nil
	locating        context.CancelFunc      // Ends the search for here that is running
	locators        sync.WaitGroup          // Those searches
	holders         map[string]holder       // Who has an address, by the address
	announced       map[string]string       // The address in a neighbor's frames, by the neighbor's MAC
	linkUp          time.Time               // Until a sweep has ended since, the network may be another
	undecided       bool                    // No sweep has ended since linkUp
	downInterface   string                  // The interface that has no link, see linkDown
	linkChange      uint64                  // The last event of the link, see setLink. LinkEvent.Change must never start again
	passiveOnly     bool                    // Nobody sweeps: who is there is known from frames only
	changes         int                     // Counts the times an address became another device's
	networkChange   int                     // Of changes, the last one that was of every address
	profiler        *DeviceProfiler         // Keeps what is known by address; may be nil
	oui             *resolve.OUIDatabase
	arpScanner      *ARPScanner
	ndpScanner      *NDPScanner
	storedIPv6      func(ctx context.Context, gatewayMAC string) ([]discovery.IPv6Address, error)
	protoManager    *Manager
	netbiosResolver *resolve.NetBIOSResolver
	mdnsResolver    *resolve.MDNSResolver // Active mDNS resolution
	mdnsListener    *resolve.MDNSListener // Passive mDNS capture
	joinMDNS        func()                // mdnsListener.Refresh
	hearMu          sync.Mutex            // Held while hearNeighbors runs
	heard           heardSoon
	mu              sync.RWMutex
	devices         map[string]*DiscoveredDevice // Key by MAC
	lastScan        time.Time
	scanning        bool
	nameResolution  bool // Enable NetBIOS/mDNS name resolution
	// nameLookups are the background lookups that follow a sweep.
	nameLookups []func(context.Context)
	deviceTTL   time.Duration  // How long to keep stale devices (fixes #829)
	nameResWg   sync.WaitGroup // Track name resolution goroutines (fixes #836)
	// life ends, by endLife, when Stop runs: it ends every sweep and name
	// lookup started before. Stop replaces it, since a reload goes on sweeping.
	life    context.Context
	endLife context.CancelFunc
	// startOver is set while the running scan has to begin again; endRound ends its sweep.
	startOver bool
	endRound  func()
	dbWriter  DBDeviceWriter // Database writer for persistence
	// gatewayOf finds the default gateway of an interface; nil knows none.
	gatewayOf func(iface string) (string, error)
	// opener sends and captures the ARP that finds duplicate addresses.
	opener capture.Opener
	// conflicts is the last sweep's addresses answered by more than one
	// hardware address, keyed by IP.
	conflicts map[string][]string
	// conflictProbe is what the last conflict probe did.
	conflictProbe ConflictProbeReport
	// scanGate refuses a sweep on an interface Seed may not send on; nil
	// sweeps any interface.
	scanGate func(iface string) error
}

// loadOUIFile layers an on-disk IEEE registry over the embedded one. It reads
// local files only: startup must never wait on the network (#2970). A missing
// file is the normal case, since the embedded registry is complete.
func loadOUIFile(oui *resolve.OUIDatabase, ouiPath string) {
	if ouiPath == "" {
		_ = oui.TryLoadIEEEFile()
		return
	}
	if err := oui.LoadFromIEEEFormat(ouiPath); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			logging.GetLogger().Warn("Failed to load OUI from file", "path", ouiPath, "error", err)
		}
		_ = oui.TryLoadIEEEFile()
		return
	}
	logging.GetLogger().Info("OUI database loaded from file", "path", ouiPath, "entries", oui.Count())
}

// NewDeviceDiscovery creates a new device discovery aggregator.
func NewDeviceDiscovery(interfaceName string, opts ...Option) *DeviceDiscovery {
	return NewDeviceDiscoveryWithOUI(interfaceName, "", opts...)
}

// NewDeviceDiscoveryWithOUI creates a new device discovery aggregator whose
// vendor lookups layer the IEEE file at ouiPath, when present, over the
// embedded registry. It does no network I/O; RefreshOUI is the download.
// opts inject optional dependencies such as the live-capture Opener (WithCapture).
func NewDeviceDiscoveryWithOUI(interfaceName, ouiPath string, opts ...Option) *DeviceDiscovery {
	oui := resolve.NewOUIDatabase()
	loadOUIFile(oui, ouiPath)

	life, endLife := context.WithCancel(context.Background())
	d := &DeviceDiscovery{
		life:            life,
		endLife:         endLife,
		interfaceName:   interfaceName,
		oui:             oui,
		arpScanner:      NewARPScanner(interfaceName, oui),
		ndpScanner:      NewNDPScanner(),
		protoManager:    NewManager(interfaceName, opts...),
		netbiosResolver: resolve.NewNetBIOSResolver(),
		mdnsResolver:    resolve.NewMDNSResolver(),
		mdnsListener:    resolve.NewMDNSListener(interfaceName),
		devices:         make(map[string]*DiscoveredDevice),
		holders:         make(map[string]holder),
		announced:       make(map[string]string),
		undecided:       true,
		hereSince:       time.Now(),
		nameResolution:  true,                       // Enabled by default
		deviceTTL:       deviceTTLHours * time.Hour, // Default: expire stale devices after 24h (fixes #829)
		opener:          resolveCapture(opts...),
	}
	d.joinMDNS = d.mdnsListener.Refresh
	d.nameLookups = []func(context.Context){d.ResolveNetBIOSNames, d.ResolveMDNSNames}
	d.protoManager.onHeard(d.hearNeighborsSoon)
	return d
}

// RefreshOUI downloads the IEEE registry to ouiPath when the copy there is
// older than maxAge, then loads it. It is the operator's opt-in callout
// (oui_max_age > 0) and runs off the startup path, bounded by
// ouiUpdateTimeoutMinutes; lookups keep using the registry already loaded
// until it finishes.
func (d *DeviceDiscovery) RefreshOUI(ouiPath string, maxAge time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), ouiUpdateTimeoutMinutes*time.Minute)
	defer cancel()

	if err := d.oui.UpdateIfNeeded(ctx, ouiPath, maxAge); err != nil {
		logging.GetLogger().Warn("Failed to refresh OUI database", "path", ouiPath, "error", err)
		return
	}
	logging.GetLogger().Info("OUI database refreshed", "path", ouiPath, "entries", d.oui.Count())
}

// Start begins background protocol captures.
func (d *DeviceDiscovery) Start() error {
	// Start mDNS listener for passive name discovery
	if d.nameResolution {
		d.mdnsListener.Start()
	}

	// Start protocol manager (LLDP/CDP/EDP captures)
	// This may fail without root/CAP_NET_RAW, but we continue with other features
	if err := d.protoManager.Start(); err != nil {
		logging.GetLogger().
			Warn("Failed to start protocol manager (passive discovery disabled)", "error", err)

		// Return nil to allow ARP scanning, port scanning, and profiling to continue
	}

	return nil
}

// Stop stops all discovery. It ends a sweep that is under way, which returns
// [context.Canceled], and its name lookups.
func (d *DeviceDiscovery) Stop() {
	d.mu.Lock()
	d.endLife()
	d.life, d.endLife = context.WithCancel(context.Background())
	d.mu.Unlock()

	// Wait for name resolution goroutines to complete (fixes #836)
	d.nameResWg.Wait()

	_ = d.arpScanner.Close() // Close ICMP pinger (fixes #818)
	d.mdnsListener.Stop()
	d.protoManager.Stop()
}

// SetDBWriter sets the database writer for device persistence.
// Once set, discovered devices will be persisted to the database after each scan.
func (d *DeviceDiscovery) SetDBWriter(w DBDeviceWriter) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.dbWriter = w
	d.arpScanner.setStoredAddresses(w.StoredAddresses)
	d.storedIPv6 = w.StoredIPv6
}

// SetGatewayLookup sets how the default gateway of an interface is found. Its MAC
// address tells the network of a device from one with the same addresses elsewhere.
func (d *DeviceDiscovery) SetGatewayLookup(gatewayOf func(iface string) (string, error)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.gatewayOf = gatewayOf
}

// setPassiveOnly says whether nobody sweeps, so that a sweep never tells who is there.
func (d *DeviceDiscovery) setPassiveOnly(passiveOnly bool) {
	d.mu.Lock()
	d.passiveOnly = passiveOnly
	d.mu.Unlock()
	d.hearNeighbors()
}

// awaitsSweep reports whether no sweep has ended yet on the network that the interface
// leads to now.
func (d *DeviceDiscovery) awaitsSweep() bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.undecided
}

// setProfiler sets who keeps what is known by address.
func (d *DeviceDiscovery) setProfiler(profiler *DeviceProfiler) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.profiler = profiler
}

// GetInterfaceName returns the current interface name.
func (d *DeviceDiscovery) GetInterfaceName() string {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.interfaceName
}

// SetInterface updates the interface for all discovery methods.
// Validates the interface exists before updating. (fixes #840).
func (d *DeviceDiscovery) SetInterface(name string) error {
	// Validate interface exists before updating any components (fixes #840)
	if _, err := net.InterfaceByName(name); err != nil {
		return fmt.Errorf("invalid interface %s: %w", name, err)
	}

	d.mu.Lock()
	if name != d.interfaceName {
		d.interfaceName = name
		d.forgetAddresses(time.Now())
		d.conflicts = nil
		d.undecided = true
		d.leaveHere()
		if d.profiler != nil {
			d.profiler.Pause()
		}
	}
	d.arpScanner.leftOvers.doubt()
	d.mu.Unlock()
	d.arpScanner.noteLeftOvers("")

	// Update all sub-components that can accept interface changes (fixes #840)
	d.arpScanner.SetInterface(name)
	d.mdnsListener.SetInterface(name)

	// A scan that is running would mix the two networks.
	d.StartOver()

	return d.protoManager.SetInterface(name)
}

// forgetAddresses drops what is known by address, as the computer is on another network
// since the given time. Must be called with mu held.
//
// Two sites cannot be told apart if they have the same range and the gateway was not
// heard or has an address that redundant routers share. A device on the link is known by
// its MAC even then. One behind a router has none, so it may be taken for the device
// that had its address at the other site.
func (d *DeviceDiscovery) forgetAddresses(since time.Time) {
	d.addressesSince, d.place, d.holders = since, discovery.DeviceNetwork{}, make(map[string]holder)
	d.announced = make(map[string]string)
	d.changeNetwork()
	if d.profiler != nil {
		d.profiler.Forget()
	}
}

// changeNetwork records that every address may be another device's now. Must be called
// with mu held.
func (d *DeviceDiscovery) changeNetwork() {
	d.changes++
	d.networkChange = d.changes
}

// Ask runs step if somebody is at ip now, with a context that ends when the computer may
// be on another network. It reports whether step ran to its end.
func (d *DeviceDiscovery) Ask(ctx context.Context, ip string, step func(context.Context)) bool {
	d.mu.RLock()
	profiler := d.profiler
	d.mu.RUnlock()
	return profiler.Ask(ctx, ip, step)
}

// HasAddress reports whether device is the one at its address, as far as is known: it was
// heard there on this network, no other was heard there later, and none answers there as
// well. Otherwise nothing found by address belongs to it.
func (d *DeviceDiscovery) HasAddress(device *DiscoveredDevice) bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.hasAddress(device)
}

// hasAddress is HasAddress for a caller that holds mu.
func (d *DeviceDiscovery) hasAddress(device *DiscoveredDevice) bool {
	if !d.heardAtAddress(device) || d.contested(device.IP) {
		return false
	}
	now, known := d.holders[device.IP]
	if !known || now.mac == device.MAC {
		return true
	}
	// A switch names its management address in frames from the MAC of a port.
	return d.announced[device.MAC] == device.IP && !device.AddressSeen.Before(now.since)
}

// heardAtAddress reports whether device was heard at its address on this network. Must be
// called with mu held.
func (d *DeviceDiscovery) heardAtAddress(device *DiscoveredDevice) bool {
	return device.IP != "" && !device.AddressSeen.Before(d.addressesSince)
}

// contested reports whether two devices answer at ip. Must be called with mu held.
func (d *DeviceDiscovery) contested(ip string) bool { return len(d.conflicts[ip]) > 1 }

// SetTargetNetworks configures extra subnets to scan.
func (d *DeviceDiscovery) SetTargetNetworks(cidrs []string) error {
	defer d.hearNeighbors() // a neighbor may be in one of them now, or no longer
	return d.arpScanner.SetTargetNetworks(cidrs)
}

// SetScanGate installs the check every sweep makes on its interface just
// before it sends: an error stops the sweep and is returned from Scan.
func (d *DeviceDiscovery) SetScanGate(gate func(iface string) error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.scanGate = gate
}

// SetSNMPCredentials lets each sweep ask the target-network addresses that
// answered no echo for SNMP (seed#2449). A nil source asks nothing.
func (d *DeviceDiscovery) SetSNMPCredentials(creds discovery.SNMPCredentialProvider) {
	d.arpScanner.SetSNMPCredentials(creds)
}

// LastSNMPProbe reports what the last sweep's SNMP probe of silent addresses
// did.
func (d *DeviceDiscovery) LastSNMPProbe() SNMPProbeReport {
	return d.arpScanner.LastSNMPProbe()
}

// SetSweepEvidence records the addresses discovery has seen in use, which
// pick the /24s a sweep of a wide target network probes (seed#2832).
func (d *DeviceDiscovery) SetSweepEvidence(addrs []netip.Addr) {
	d.arpScanner.SetSweepEvidence(addrs)
}

// ReadNeighbourCache returns this device's own neighbour cache as the kernel
// holds it right now (#328).
//
// Unfiltered on purpose: an operator debugging why an IP is not resolving to a
// MAC needs to see what is actually in the cache, including entries outside the
// configured discovery scope.
func (d *DeviceDiscovery) ReadNeighbourCache() ([]*ARPEntry, error) {
	return d.arpScanner.ReadNeighbourCache()
}

// NeighbourTableUnreadable reports whether the last sweep could not use this
// computer's ARP table, and so missed the devices that ignore ping.
func (d *DeviceDiscovery) NeighbourTableUnreadable() bool {
	return d.arpScanner.NeighbourTableUnreadable()
}

// LastSweepCoverage reports how much of each network the last sweep probed.
func (d *DeviceDiscovery) LastSweepCoverage() []SweepCoverage {
	return d.arpScanner.LastSweepCoverage()
}

// PingSweepUnavailable reports why the last sweep could not open an ICMP socket,
// or "" when it could (seed#2629).
func (d *DeviceDiscovery) PingSweepUnavailable() string {
	return d.arpScanner.PingSweepUnavailable()
}

// GetTargetNetworks returns the configured target networks.
func (d *DeviceDiscovery) GetTargetNetworks() []string {
	return d.arpScanner.GetTargetNetworks()
}

// GetDevices returns all discovered devices.
// Returns copies to prevent external mutation of internal state.
func (d *DeviceDiscovery) GetDevices() []*DiscoveredDevice {
	d.mu.RLock()
	defer d.mu.RUnlock()

	devices := make([]*DiscoveredDevice, 0, len(d.devices))
	for _, device := range d.devices {
		devices = append(devices, copyDevice(device))
	}
	return devices
}

// GetDevice returns a specific device by MAC.
// Returns a copy to prevent external mutation of internal state.
func (d *DeviceDiscovery) GetDevice(mac string) *DiscoveredDevice {
	d.mu.RLock()
	defer d.mu.RUnlock()
	device := d.devices[normalizeMac(mac)]
	if device == nil {
		return nil
	}
	return copyDevice(device)
}

// GetDeviceByIP returns a device by IP address, the record with a MAC address if there
// are two.
// Returns a copy to prevent external mutation of internal state.
func (d *DeviceDiscovery) GetDeviceByIP(ip string) *DiscoveredDevice {
	d.mu.RLock()
	defer d.mu.RUnlock()

	var found *DiscoveredDevice
	for _, device := range d.devices {
		if device.IP == ip && (found == nil || device.MAC != "") {
			found = device
		}
	}
	if found == nil {
		return nil
	}
	return copyDevice(found)
}

// Count returns the number of discovered devices.
func (d *DeviceDiscovery) Count() int {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return len(d.devices)
}

// IsScanning returns true if a scan is in progress.
func (d *DeviceDiscovery) IsScanning() bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.scanning
}

// LastScan returns the time of the last completed scan.
func (d *DeviceDiscovery) LastScan() time.Time {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.lastScan
}

// GetSubnetInfo returns network information.
func (d *DeviceDiscovery) GetSubnetInfo() (string, string) {
	return d.arpScanner.GetSubnetInfo()
}

// GetStatus returns the current discovery status.
func (d *DeviceDiscovery) GetStatus() *Status {
	d.mu.RLock()
	defer d.mu.RUnlock()

	subnet, localIP := d.arpScanner.GetSubnetInfo()

	return &Status{
		Scanning:    d.scanning,
		DeviceCount: len(d.devices),
		LastScan:    d.lastScan,
		Subnet:      subnet,
		LocalIP:     localIP,
		Interface:   d.interfaceName,
	}
}

// ClearDevices clears all discovered devices.
func (d *DeviceDiscovery) ClearDevices() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.devices = make(map[string]*DiscoveredDevice)
}

// SetNameResolution enables or disables NetBIOS/mDNS name resolution.
func (d *DeviceDiscovery) SetNameResolution(enabled bool) {
	d.mu.Lock()
	d.nameResolution = enabled
	d.mu.Unlock()
}

// GetOUIDatabase returns the OUI database for vendor lookups.
// This allows other discovery components (Bluetooth, WiFi) to share the same OUI data.
func (d *DeviceDiscovery) GetOUIDatabase() *resolve.OUIDatabase {
	return d.oui
}

// ResolveNetBIOSNames triggers active NetBIOS name resolution for discovered devices.
// This is done asynchronously to avoid blocking the scan process.
func (d *DeviceDiscovery) ResolveNetBIOSNames(ctx context.Context) {
	if d.netbiosResolver == nil || !d.nameResolution {
		return
	}

	d.mu.RLock()
	changes, profiler := d.changes, d.profiler
	var ips []string
	for _, device := range d.devices {
		// Resolve for all devices without a NetBIOS name (not just local)
		if d.hasAddress(device) && device.NetBIOSName == "" {
			ips = append(ips, device.IP)
		}
	}
	d.mu.RUnlock()

	names := make(map[string]string, len(ips))
	profiler.AskAll(ctx, ips, func(ctx context.Context, ips []string) {
		logging.GetLogger().DebugContext(ctx, "NetBIOS: resolving names", "count", len(ips))

		// Only devices without a name are asked for, so a name kept for the address is
		// that of another device.
		d.netbiosResolver.ClearCache()
		for _, result := range d.netbiosResolver.ResolveBatch(ctx, ips) {
			if result.Err == nil && result.Name != "" {
				names[result.IP] = result.Name
			}
		}
	})
	d.storeNames(changes, names, func(device *DiscoveredDevice, name string) { device.NetBIOSName = name })
}

// ResolveMDNSNames triggers active mDNS name resolution for discovered devices.
// This queries devices directly for their .local hostname (Bonjour/Avahi).
func (d *DeviceDiscovery) ResolveMDNSNames(ctx context.Context) {
	if d.mdnsResolver == nil || !d.nameResolution {
		return
	}

	d.mu.RLock()
	changes, profiler := d.changes, d.profiler
	var ips []string
	for _, device := range d.devices {
		// Resolve for all devices without an mDNS name
		if d.hasAddress(device) && device.MDNSName == "" {
			ips = append(ips, device.IP)
		}
	}
	d.mu.RUnlock()

	names := make(map[string]string, len(ips))
	profiler.AskAll(ctx, ips, func(ctx context.Context, ips []string) {
		logging.GetLogger().DebugContext(ctx, "mDNS: resolving names", "count", len(ips))

		// Only devices without a name are asked for, so a name kept for the address is
		// that of another device.
		d.mdnsResolver.ClearCache()
		for _, result := range d.mdnsResolver.ResolveBatch(ctx, ips) {
			if result.Err == nil && result.Name != "" {
				names[result.IP] = result.Name
			}
		}
	})
	d.storeNames(changes, names, func(device *DiscoveredDevice, name string) {
		device.MDNSName = name
		if !containsMethod(device.DiscoveryMethod, MethodMDNS) {
			device.DiscoveryMethod = append(device.DiscoveryMethod, MethodMDNS)
		}
	})
}

// storeNames gives the devices the names found for their addresses. The lookups take
// a while, so it asks the devices known now, not those of when they began (#987). A name
// is dropped if its address may have become another device's since changes was read, and
// asked for again after the next sweep.
func (d *DeviceDiscovery) storeNames(
	changes int, byIP map[string]string, store func(*DiscoveredDevice, string),
) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.networkChange > changes {
		return
	}
	for _, device := range d.devices {
		name, found := byIP[device.IP]
		if found && d.holders[device.IP].change <= changes && d.hasAddress(device) {
			store(device, name)
			device.DisplayName = device.ComputeDisplayName()
		}
	}
}
