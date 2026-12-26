package enumerate

// devices_scan.go contains DeviceDiscovery.Scan plus the per-protocol merge
// helpers (ARP/LLDP/CDP/EDP/NDP), the duplicate-IP detector, the vendor /
// mDNS / display-name post-processing pass, and the small helpers shared
// between them.

import (
	"context"
	"maps"
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// Scan performs an active network scan and aggregates results. If StartOver is called
// meanwhile, what was found is dropped and the scan begins again.
// Returns ErrScanInProgress if a scan is already running.
func (d *DeviceDiscovery) Scan(ctx context.Context) error {
	return d.scan(ctx, false)
}

// ScanAfterLinkUp is Scan for an interface that may still be waiting for its address.
func (d *DeviceDiscovery) ScanAfterLinkUp(ctx context.Context) error {
	return d.scan(ctx, true)
}

func (d *DeviceDiscovery) scan(ctx context.Context, awaitAddress bool) error {
	d.mu.Lock()
	if d.scanning {
		d.mu.Unlock()
		return ErrScanInProgress
	}
	if err := d.mayScan(); err != nil {
		d.mu.Unlock()
		return err
	}
	d.scanning = true
	life := d.life
	d.mu.Unlock()

	for ; ; awaitAddress = true {
		err := d.scanRound(ctx, life, awaitAddress)

		d.mu.Lock()
		startOver := d.startOver && ctx.Err() == nil && life.Err() == nil
		d.startOver = false
		if startOver {
			err = d.mayScan()
		}
		if !startOver || err != nil {
			d.scanning = false
			d.lastScan = time.Now()
			d.mu.Unlock()
			return err
		}
		d.mu.Unlock()
		logging.GetLogger().InfoContext(ctx, "The network may have changed: the scan starts over")
	}
}

// StartOver makes the scan that is running drop what it has found and begin again, as
// the interface may lead to another network now. It reports false if no scan is running.
func (d *DeviceDiscovery) StartOver() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.scanning {
		return false
	}
	d.startOver = true
	if d.endRound != nil {
		d.endRound()
	}
	return true
}

func (d *DeviceDiscovery) startsOver() bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.startOver
}

// mayScan asks the scan gate. Must be called with d.mu held.
func (d *DeviceDiscovery) mayScan() error {
	if d.scanGate == nil {
		return nil
	}
	return d.scanGate(d.interfaceName)
}

// scanRound sweeps the networks and keeps what it found, unless the scan starts over.
func (d *DeviceDiscovery) scanRound(ctx, life context.Context, awaitAddress bool) error {
	ctx, endRound := untilStopped(ctx, life)
	defer endRound()
	d.mu.Lock()
	d.endRound = endRound
	d.mu.Unlock()
	if d.startsOver() { // asked for before there was a round to end
		return nil
	}

	d.mdnsListener.Refresh()
	if awaitAddress {
		d.arpScanner.awaitAddress(ctx)
	}
	d.mu.RLock()
	iface, storedIPv6 := d.interfaceName, d.storedIPv6
	d.mu.RUnlock()
	site := d.networks().gatewayMAC // as of the last scan
	var stored func(context.Context) ([]discovery.IPv6Address, error)
	if storedIPv6 != nil {
		stored = func(ctx context.Context) ([]discovery.IPv6Address, error) { return storedIPv6(ctx, site) }
	}
	ndpCtx, endNDP := context.WithCancel(ctx)
	var (
		ndp  ndpSweep
		ipv6 sync.WaitGroup
	)
	defer ipv6.Wait()
	ipv6.Go(func() { ndp = d.ndpScanner.sweep(ndpCtx, iface, stored) })
	defer endNDP()
	if err := d.arpScanner.Scan(ctx); err != nil {
		return err
	}
	if d.startsOver() {
		return nil // the duplicate addresses would be those of the network before
	}
	d.probeConflicts(ctx)
	ipv6.Wait()
	if err := life.Err(); err != nil {
		return err // half a sweep, and nobody is left to read it
	}
	if d.startsOver() {
		return nil
	}

	ndp.gatewayMAC = site
	d.aggregateResults(ndp)

	// NetBIOS for Windows, mDNS for Apple/Linux
	d.startNameLookups(life)

	return nil
}

// nameLookupTime bounds the name lookups of one scan. What is left is looked up after
// the next, in another order.
const nameLookupTime = 2 * time.Minute

// startNameLookups looks the found devices' names up in the background, until life
// ends. The lookups outlast the scan, whose caller ends its context when it returns.
// Stop waits for them (fixes #836), and ends life under d.mu, so none starts once it
// waits.
func (d *DeviceDiscovery) startNameLookups(life context.Context) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.nameResolution || life.Err() != nil {
		return
	}
	for _, resolveNames := range d.nameLookups {
		d.nameResWg.Go(func() {
			lookupCtx, end := context.WithTimeout(life, nameLookupTime)
			defer end()
			resolveNames(lookupCtx)
		})
	}
}

// untilStopped is ctx, ended early when life ends. The caller calls the
// returned func when it is done with it.
func untilStopped(ctx, life context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	detach := context.AfterFunc(life, cancel)
	return ctx, func() {
		detach()
		cancel()
	}
}

// networks are those of the last sweep.
func (d *DeviceDiscovery) networks() sweepNetworks {
	d.mu.RLock()
	gatewayOf, iface := d.gatewayOf, d.interfaceName
	d.mu.RUnlock()
	gateway := ""
	if gatewayOf != nil {
		var err error
		if gateway, err = gatewayOf(iface); err != nil {
			logging.GetLogger().Debug("No gateway to tell the network by", "interface", iface, "error", err)
		}
	}
	return d.arpScanner.networks(gateway, ownAddresses())
}

// aggregateResults combines ARP scan results with protocol discovery.
func (d *DeviceDiscovery) aggregateResults(ndp ndpSweep) {
	networks := d.networks()
	if ndp.gatewayMAC != "" && ndp.gatewayMAC != networks.gatewayMAC {
		networks.covered = nil // the devices here were not asked over IPv6
	}
	if ndp.err != nil {
		logging.GetLogger().Warn("Cannot tell which IPv6 devices are there, so no device counts as missed",
			"error", ndp.err)
		networks.covered = nil
	}

	d.mu.Lock()
	heard := d.mergeARPResults()
	d.mergeLLDPResults()
	d.mergeCDPResults()
	d.mergeEDPResults()
	overIPv6 := d.mergeNDPNeighbors(ndp.neighbors)
	d.mergeMDNSNames()
	d.expireStaleDevices() // Remove old devices to prevent unbounded growth (fixes #829)
	d.detectDuplicateIPs()
	d.ensureVendorInfo()
	d.computeDisplayNames()

	// Copy devices for persistence (must be done under lock)
	sweep := discovery.DeviceSweep{
		At: time.Now(), Heard: make(map[*DiscoveredDevice]discovery.Hearing, len(heard)),
		Covered: networks.covered, NotAsked: append(d.arpScanner.addressesNotAsked(), ndp.notAsked...),
		LinkLocalGone: ndp.linkLocalGone, AskedIPv6: ndp.asked,
		NoSNMP: d.arpScanner.noSNMP(),
	}
	dbWriter := d.dbWriter
	if dbWriter != nil {
		sweep.Devices = slices.Collect(maps.Values(d.devices))
		for device, snmpOnly := range heard {
			sweep.Heard[device] = discovery.Hearing{
				Network: networks.of(device.IP), SNMPOnly: snmpOnly, IPv6: overIPv6[device],
			}
		}
		for device, addresses := range overIPv6 {
			if _, alsoOverIPv4 := heard[device]; !alsoOverIPv4 {
				sweep.Heard[device] = discovery.Hearing{IPv6Only: true, IPv6: addresses}
			}
		}
	}
	d.mu.Unlock()

	// Persist devices outside of lock to avoid holding it during I/O
	if dbWriter != nil && len(sweep.Devices) > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), dbPersistTimeoutSeconds*time.Second)
		defer cancel()
		if err := dbWriter.PersistSweep(ctx, sweep); err != nil {
			logging.GetLogger().
				Warn("Failed to persist devices to database", "error", err, "count", len(sweep.Devices))
		}
	}
}

// expireStaleDevices removes devices that haven't been seen within deviceTTL.
// This prevents unbounded memory growth when devices leave the network.
// Must be called with d.mu held. (fixes #829).
func (d *DeviceDiscovery) expireStaleDevices() {
	if d.deviceTTL <= 0 {
		return // TTL disabled
	}

	cutoff := time.Now().Add(-d.deviceTTL)
	expired := 0
	for key, device := range d.devices {
		if device.LastSeen.Before(cutoff) {
			delete(d.devices, key)
			expired++
		}
	}
	if expired > 0 {
		logging.GetLogger().Info("Expired stale devices", "count", expired, "ttl", d.deviceTTL)
	}
}

// mergeARPResults merges ARP scan entries into devices, and returns the devices that
// the sweep heard, each with whether it answered SNMP only. Must be called with mu held.
func (d *DeviceDiscovery) mergeARPResults() map[*DiscoveredDevice]bool {
	heard := make(map[*DiscoveredDevice]bool)
	for _, arp := range d.arpScanner.GetEntries() {
		if arp.LastSeen.IsZero() {
			continue // a neighbour of before; the device may be gone
		}
		mac := arp.MAC
		// Use IP as key for PING_ONLY entries (no MAC available)
		key := mac
		if key == "" {
			key = "ip:" + arp.IP
		}

		device, exists := d.devices[key]
		if !exists {
			device = &DiscoveredDevice{
				MAC:             mac,
				DiscoveryMethod: []Method{},
			}
			d.devices[key] = device
		}

		device.IP = arp.IP
		device.Vendor = arp.Vendor
		device.TTL = arp.TTL
		device.OSGuess = arp.OSGuess
		device.LastSeen = discovery.LastHeard(device.LastSeen, arp.LastSeen, time.Now())
		device.AddressSeen = arp.LastSeen
		device.IsLocal = arp.IsLocal
		if arp.Hostname != "" {
			device.Hostname = arp.Hostname
		}

		method := MethodARP
		switch {
		case mac != "":
		case arp.State == stateSNMPOnly:
			method = MethodSNMP
		default:
			method = MethodPING
		}
		if !containsMethod(device.DiscoveryMethod, method) {
			device.DiscoveryMethod = append(device.DiscoveryMethod, method)
		}
		heard[device] = arp.State == stateSNMPOnly
	}
	return heard
}

// mergeLLDPResults merges LLDP neighbor data into devices. Must be called with mu held.
func (d *DeviceDiscovery) mergeLLDPResults() {
	for _, lldp := range d.protoManager.GetLLDPNeighbors() {
		mac := normalizeMac(lldp.SourceMAC)
		device := d.getOrCreateDevice(mac)

		device.LLDPInfo = &LLDPDeviceInfo{
			ChassisID:         lldp.ChassisID,
			PortID:            lldp.PortID,
			PortDescription:   lldp.PortDescription,
			SystemName:        lldp.SystemName,
			SystemDescription: lldp.SystemDescription,
			Capabilities:      lldp.SystemCapabilities,
			ManagementAddress: lldp.ManagementAddress,
		}

		mergeNeighbor(device, MethodLLDP, lldp.SystemName, lldp.ManagementAddress, lldp.LastSeen)
	}
}

// mergeCDPResults merges CDP neighbor data into devices. Must be called with mu held.
func (d *DeviceDiscovery) mergeCDPResults() {
	for _, cdp := range d.protoManager.GetCDPNeighbors() {
		mac := normalizeMac(cdp.SourceMAC)
		device := d.getOrCreateDevice(mac)

		device.CDPInfo = &CDPDeviceInfo{
			DeviceID:          cdp.DeviceID,
			PortID:            cdp.PortID,
			Platform:          cdp.Platform,
			SoftwareVersion:   cdp.SoftwareVersion,
			Capabilities:      cdp.Capabilities,
			ManagementAddress: cdp.ManagementAddress,
			NativeVLAN:        cdp.NativeVLAN,
		}

		mergeNeighbor(device, MethodCDP, cdp.DeviceID, cdp.ManagementAddress, cdp.LastSeen)
	}
}

// mergeEDPResults merges EDP neighbor data into devices. Must be called with mu held.
func (d *DeviceDiscovery) mergeEDPResults() {
	for _, edp := range d.protoManager.GetEDPNeighbors() {
		mac := normalizeMac(edp.SourceMAC)
		device := d.getOrCreateDevice(mac)

		device.EDPInfo = &EDPDeviceInfo{
			DeviceID:        edp.DeviceID,
			DisplayName:     edp.DisplayName,
			PortID:          edp.PortID,
			Platform:        edp.Platform,
			SoftwareVersion: edp.SoftwareVersion,
			VLAN:            edp.VLAN,
		}

		hostname := edp.DisplayName
		if hostname == "" {
			hostname = edp.DeviceID
		}
		mergeNeighbor(device, MethodEDP, hostname, edp.ManagementAddress, edp.LastSeen)
	}
}

// mergeNeighbor records that a neighbor's frame was heard at heard, and takes the
// name and address from it that the device does not have yet.
func mergeNeighbor(device *DiscoveredDevice, method Method, hostname, address string, heard time.Time) {
	if device.Hostname == "" {
		device.Hostname = hostname
	}
	if device.IP == "" {
		device.IP = address
	}
	device.LastSeen = discovery.LastHeard(device.LastSeen, heard, time.Now())
	if device.IP == address {
		device.AddressSeen = discovery.LastHeard(device.AddressSeen, heard, time.Now())
	}
	if !containsMethod(device.DiscoveryMethod, method) {
		device.DiscoveryMethod = append(device.DiscoveryMethod, method)
	}
}

// mergeNDPNeighbors folds IPv6 addresses into the device map, and returns the devices
// heard, each with the addresses. One that was not heard makes no device. Must be called
// with mu held.
func (d *DeviceDiscovery) mergeNDPNeighbors(neighbors []NDPNeighbor) map[*DiscoveredDevice][]string {
	heard := make(map[*DiscoveredDevice][]string)
	for _, ndp := range neighbors {
		if _, known := d.devices[ndp.MAC]; !known && ndp.LastSeen.IsZero() {
			continue
		}
		device := d.getOrCreateDevice(ndp.MAC)
		d.mergeNDPNeighborIntoDevice(device, ndp)
		if !ndp.LastSeen.IsZero() {
			heard[device] = append(heard[device], ndp.IPv6)
		}
	}
	return heard
}

// mergeNDPNeighborIntoDevice updates a device with NDP neighbor information.
func (d *DeviceDiscovery) mergeNDPNeighborIntoDevice(device *DiscoveredDevice, ndp NDPNeighbor) {
	updateDeviceIPv6Addresses(device, ndp.IPv6)

	if ndp.IsRouter {
		device.IsRouter = true
	}

	updateDeviceNDPInfo(device, ndp)

	device.LastSeen = discovery.LastHeard(device.LastSeen, ndp.LastSeen, time.Now())

	if !containsMethod(device.DiscoveryMethod, MethodNDP) {
		device.DiscoveryMethod = append(device.DiscoveryMethod, MethodNDP)
	}
}

// updateDeviceIPv6Addresses adds an IPv6 address to the device if valid and not already present.
func updateDeviceIPv6Addresses(device *DiscoveredDevice, ipv6 string) {
	if ipv6 == "" {
		return
	}

	if device.IPv6Address == "" {
		device.IPv6Address = ipv6
	}

	// Fixes #884: Limit IPv6 addresses to prevent unbounded growth
	if len(device.IPv6Addresses) < maxIPv6AddressesPerDevice {
		if !containsIPv6(device.IPv6Addresses, ipv6) {
			device.IPv6Addresses = append(device.IPv6Addresses, ipv6)
		}
	}
}

// updateDeviceNDPInfo creates or updates the NDPInfo on a device.
func updateDeviceNDPInfo(device *DiscoveredDevice, ndp NDPNeighbor) {
	if device.NDPInfo == nil {
		device.NDPInfo = &NDPDeviceInfo{
			LinkLayerAddress: ndp.MAC,
			IsRouter:         ndp.IsRouter,
		}
	} else {
		device.NDPInfo.IsRouter = ndp.IsRouter
	}
}

// ConflictProbeReport is what the last duplicate-address probe did: how many
// local neighbours it asked, which addresses answered, and, when it could not
// run, why. A probe that could not run leaves the duplicates the previous one
// found in place, since it learned nothing either way.
type ConflictProbeReport struct {
	Asked    int
	Answered []string
	// Saturated lists the addresses more hardware addresses answered for than
	// the probe keeps: each is reported as a duplicate, and is a likely sign
	// of ARP spoofing.
	Saturated   []string
	Unavailable string
}

// IPConflicts is the last probe's addresses answered by more than one
// hardware address, keyed by IP, with those hardware addresses sorted. The
// problem detector reads its duplicate addresses from here rather than from
// device flags, because the neighbour table may name a claimer under its own
// address and no inventoried device under the duplicated one.
func (d *DeviceDiscovery) IPConflicts() map[string][]string {
	d.mu.RLock()
	defer d.mu.RUnlock()
	out := make(map[string][]string, len(d.conflicts))
	for ip, macs := range d.conflicts {
		out[ip] = slices.Clone(macs)
	}
	return out
}

// LastConflictProbe reports what the last duplicate-address probe did.
func (d *DeviceDiscovery) LastConflictProbe() ConflictProbeReport {
	d.mu.RLock()
	defer d.mu.RUnlock()
	report := d.conflictProbe
	report.Answered = slices.Clone(report.Answered)
	report.Saturated = slices.Clone(report.Saturated)
	return report
}

// probeConflicts asks every local neighbour the ARP scan found by broadcast
// ARP and keeps the addresses more than one device answered for. A probe that
// cannot run (no live capture, or no address to ask from) keeps the previous
// result rather than clearing it, and says why once.
func (d *DeviceDiscovery) probeConflicts(ctx context.Context) {
	var targets []netip.Addr
	for _, entry := range d.arpScanner.GetEntries() {
		if addr, err := netip.ParseAddr(entry.IP); err == nil && entry.MAC != "" && entry.IsLocal && addr.Is4() {
			targets = append(targets, addr)
		}
	}
	d.mu.RLock()
	iface := d.interfaceName
	d.mu.RUnlock()

	probeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), conflictBudget)
	defer cancel()
	heard, err := probeARP(probeCtx, d.opener, iface, targets)
	d.mu.Lock()
	defer d.mu.Unlock()
	previous := d.conflictProbe.Unavailable
	d.conflictProbe = ConflictProbeReport{Asked: len(targets)}
	if err != nil {
		d.conflictProbe.Unavailable = err.Error()
		if d.conflictProbe.Unavailable != previous {
			logging.GetLogger().WarnContext(ctx, "Duplicate IP probe could not run; keeping the last result",
				"interface", iface, "error", err)
		}
		return
	}
	answers := answersFrom(heard)
	d.conflictProbe.Answered = slices.Sorted(maps.Keys(answers))
	d.conflictProbe.Saturated = saturatedFrom(heard)
	d.conflicts = conflictsFrom(answers)
	if len(d.conflictProbe.Saturated) > 0 {
		logging.GetLogger().WarnContext(ctx, "More devices answered ARP for an address than the duplicate IP "+
			"probe keeps; this is a likely sign of ARP spoofing", "interface", iface,
			"addresses", d.conflictProbe.Saturated, "kept_per_address", conflictMaxClaimants)
	}
	logging.GetLogger().DebugContext(ctx, "Duplicate IP probe complete",
		"asked", len(targets), "answered", len(answers), "duplicates", len(d.conflicts))
}

// detectDuplicateIPs flags each inventoried device whose address the last
// conflict probe found answered by more than one device, and clears the flag
// on the rest. A hardware address seen only in a probe reply never becomes a
// device: it is evidence for the conflict (IPConflicts), not inventory.
// Must be called with mu held.
func (d *DeviceDiscovery) detectDuplicateIPs() {
	for _, device := range d.devices {
		device.HasDuplicateIP, device.DuplicateMACs = false, nil
		macs := d.conflicts[device.IP]
		if device.MAC == "" || len(macs) == 0 || !d.hasAddress(device) {
			continue
		}
		device.HasDuplicateIP = true
		device.DuplicateMACs = collectOtherMACs(macs, device.MAC)
	}
}

// collectOtherMACs returns all MACs from the slice except the excluded one.
func collectOtherMACs(macs []string, excludeMAC string) []string {
	others := make([]string, 0, len(macs))
	for _, mac := range macs {
		if mac != excludeMAC {
			others = append(others, mac)
		}
	}
	return others
}

// isLocallyAdministeredMAC checks if a MAC address is locally administered.
// LAAs have the second-least-significant bit of the first octet set to 1.
// These are typically used by VMs, containers, or MAC randomization features.
func isLocallyAdministeredMAC(mac string) bool {
	if len(mac) < macOctetMinLen {
		return false
	}
	// Parse first octet (handles both AA:BB:CC and AA-BB-CC formats)
	firstOctet := mac[:macOctetMinLen]
	var b byte
	for i := range macOctetMinLen {
		c := firstOctet[i]
		b <<= 4
		switch {
		case c >= '0' && c <= '9':
			b |= c - '0'
		case c >= 'A' && c <= 'F':
			b |= c - 'A' + hexLetterOffset
		case c >= 'a' && c <= 'f':
			b |= c - 'a' + hexLetterOffset
		default:
			return false
		}
	}
	// Check the locally administered bit (second bit from right of first octet)
	return (b & localAdminBit) != 0
}

// ensureVendorInfo populates vendor information for devices missing it. Must be called with mu held.
func (d *DeviceDiscovery) ensureVendorInfo() {
	if d.oui == nil {
		logging.GetLogger().Warn("OUI database not available for vendor lookup")
		return
	}

	vendorCount := 0
	laaCount := 0
	for _, device := range d.devices {
		if device.Vendor == "" && device.MAC != "" {
			// Check if this is a locally administered address
			if isLocallyAdministeredMAC(device.MAC) {
				device.Vendor = "LAA"
				laaCount++
				continue
			}
			vendor := d.oui.LookupWithDefault(device.MAC, "Unknown")
			device.Vendor = vendor
			if vendor != "Unknown" {
				vendorCount++
			}
		}
	}
	logging.GetLogger().Info("Vendor info populated",
		"total_devices", len(d.devices),
		"vendors_found", vendorCount,
		"private_macs", laaCount,
		"oui_entries", d.oui.Count())
}

// mergeMDNSNames merges passively captured mDNS names into devices. Must be called with mu held.
func (d *DeviceDiscovery) mergeMDNSNames() {
	if d.mdnsListener == nil {
		return
	}

	mdnsNames := d.mdnsListener.GetNames()
	for _, device := range d.devices {
		if d.hasAddress(device) && device.MDNSName == "" {
			if name, ok := mdnsNames[device.IP]; ok {
				device.MDNSName = name
				if !containsMethod(device.DiscoveryMethod, MethodMDNS) {
					device.DiscoveryMethod = append(device.DiscoveryMethod, MethodMDNS)
				}
			}
		}
	}
}

// computeDisplayNames computes the best display name for all devices. Must be called with mu held.
func (d *DeviceDiscovery) computeDisplayNames() {
	for _, device := range d.devices {
		device.DisplayName = device.ComputeDisplayName()
	}
}

// getOrCreateDevice returns an existing device or creates a new one.
func (d *DeviceDiscovery) getOrCreateDevice(mac string) *DiscoveredDevice {
	device, exists := d.devices[mac]
	if !exists {
		device = &DiscoveredDevice{
			MAC:             mac,
			DiscoveryMethod: []Method{},
		}
		d.devices[mac] = device
	}
	return device
}

// containsMethod checks if a method is in the slice.
func containsMethod(methods []Method, method Method) bool {
	return slices.Contains(methods, method)
}

// containsIPv6 checks if an IPv6 address is in the slice.
func containsIPv6(addresses []string, addr string) bool {
	return slices.Contains(addresses, addr)
}
