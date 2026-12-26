package enumerate

// devices_scan.go contains DeviceDiscovery.Scan plus the per-protocol merge
// helpers (ARP/LLDP/CDP/EDP/NDP), the duplicate-IP detector, the vendor /
// mDNS / display-name post-processing pass, and the small helpers shared
// between them.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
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
// Until a sweep has ended, nothing is asked at the addresses of the network before.
func (d *DeviceDiscovery) StartOver() bool {
	d.mu.Lock()
	d.leaveNetwork()
	if d.passiveOnly {
		d.forgetAddresses(d.linkUp) // no sweep will tell whether it is the same network
	}
	scanning := d.scanning
	d.mu.Unlock()
	d.arpScanner.noteLeftOvers(d.gateway())
	d.ndpScanner.noteLeftOvers(d.GetInterfaceName())
	d.locate()
	return scanning
}

// setLink takes in whether an interface has a link. Without one, the scan that is running
// and everything that is being asked end, as it would leave by another interface now, and
// nothing is sent until the link is up or another interface is watched. It may be one that
// SetInterface chooses only later. change is that of the event: setLink ignores one that is
// older than the last, and reports false.
func (d *DeviceDiscovery) setLink(iface string, up bool, change uint64) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if change <= d.linkChange {
		return false
	}
	d.linkChange = change
	d.downInterface = ""
	if !up {
		d.downInterface = iface
	}
	if d.linkDown() {
		d.leaveNetwork()
	}
	return true
}

// linkDown reports that the interface has lost its link. Must be called with mu held.
func (d *DeviceDiscovery) linkDown() bool {
	return d.downInterface != "" && d.downInterface == d.interfaceName
}

// leaveNetwork pauses until it is known which network the interface leads to. Must be
// called with mu held.
func (d *DeviceDiscovery) leaveNetwork() {
	d.linkUp, d.undecided = time.Now(), true
	d.leaveHere()
	d.changeNetwork()
	d.arpScanner.leftOvers.doubt()
	d.ndpScanner.leftOvers.doubt()
	d.mdnsListener.Forget()
	if d.profiler != nil {
		d.profiler.Pause()
	}
	if d.scanning {
		d.startOver = true
		if d.endRound != nil {
			d.endRound()
		}
	}
}

// errLinkDown refuses a scan on an interface without a link.
var errLinkDown = errors.New("the interface has no link")

func (d *DeviceDiscovery) startsOver() bool {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.startOver
}

// refusedError is why a scan was not begun. It says nothing about the network, and stays
// the same until somebody plugs in a cable or approves the interface.
type refusedError struct{ error }

func (e refusedError) Unwrap() error { return e.error }

// ScanFailureLevel is Debug for a scan that did not have to begin.
func ScanFailureLevel(err error) slog.Level {
	if _, refused := errors.AsType[refusedError](err); refused {
		return slog.LevelDebug
	}
	return slog.LevelWarn
}

// mayScan asks for the link and the scan gate. Must be called with d.mu held.
func (d *DeviceDiscovery) mayScan() error {
	if d.linkDown() {
		return refusedError{fmt.Errorf("%s: %w", d.interfaceName, errLinkDown)}
	}
	if d.scanGate == nil {
		return nil
	}
	if err := d.scanGate(d.interfaceName); err != nil {
		return refusedError{err}
	}
	return nil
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

	if awaitAddress {
		d.arpScanner.awaitAddress(ctx)
	}
	d.joinMDNS() // needs the address
	d.mu.RLock()
	iface, storedIPv6 := d.interfaceName, d.storedIPv6
	d.mu.RUnlock()
	site := d.arpScanner.networks(d.gateway(), ownAddresses()).gatewayMAC // as of the last scan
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
	began := time.Now()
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
	if !d.aggregateResults(began, ndp) {
		return nil
	}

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

// judgeNetwork forgets the addresses of the network before if the sweep that began at
// began was on another one. Must be called with mu held.
func (d *DeviceDiscovery) judgeNetwork(networks sweepNetworks, gateway string, began time.Time) {
	now := discovery.DeviceNetwork{Prefix: networks.own, GatewayMAC: networks.gatewayMAC}
	here := discovery.DeviceNetwork{Prefix: networks.own, GatewayMAC: networks.router}
	if d.contested(gateway) {
		now.GatewayMAC, here.GatewayMAC = "", "" // one of two
	}
	if d.place.Match(now) == discovery.AnotherNetwork {
		logging.GetLogger().Info("The computer is on another network", "range", now.Prefix, "gateway", gateway)
		d.forgetAddresses(began)
		if !d.undecided { // otherwise they were dropped when the link came up
			d.mdnsListener.Forget()
		}
		if d.conflictProbe.Unavailable != "" {
			d.conflicts = nil // of the network before
		}
	}
	d.place = d.place.With(now)
	d.undecided = false
	d.setHere(d.here.With(here))
	d.gatewayMissed++
	if here.GatewayMAC != "" {
		d.gatewayMissed = 0
	}
	d.sweptHere = d.here
}

// notePresent tells the profiler where somebody is. Must be called with mu held.
func (d *DeviceDiscovery) notePresent(present map[string]bool) {
	if d.profiler == nil {
		return
	}
	for ip := range present {
		if d.contested(ip) {
			d.profiler.ForgetAddress(ip) // whose it is, nobody can say
			delete(present, ip)
		}
	}
	d.profiler.SetPresent(present)
}

// changeHolder records that the sweep that began at began heard mac at ip. If another
// device had the address, what is known by it is forgotten. Must be called with mu held.
func (d *DeviceDiscovery) changeHolder(ip, mac string, began time.Time) {
	before, known := d.holders[ip]
	if mac == "" || mac == before.mac || known && d.contested(ip) {
		return
	}
	if !known {
		d.holders[ip] = holder{mac: mac}
		return
	}
	d.changes++
	d.holders[ip] = holder{mac: mac, since: began, change: d.changes}
	d.mdnsListener.ForgetAddress(ip)
	if d.profiler != nil {
		d.profiler.ForgetAddress(ip)
	}
}

// gateway is the default gateway of the interface, "" if it is not known.
func (d *DeviceDiscovery) gateway() string {
	d.mu.RLock()
	gatewayOf, iface := d.gatewayOf, d.interfaceName
	d.mu.RUnlock()
	if gatewayOf == nil {
		return ""
	}
	gateway, err := gatewayOf(iface)
	if err != nil {
		logging.GetLogger().Debug("No gateway to tell the network by", "interface", iface, "error", err)
		return ""
	}
	return gateway
}

// aggregateResults combines the results of the ARP scan that began at began and of the IPv6
// one with protocol discovery. It reports false if the scan starts over instead.
func (d *DeviceDiscovery) aggregateResults(began time.Time, ndp ndpSweep) bool {
	gateway := d.gateway()
	networks := d.arpScanner.networks(gateway, ownAddresses())
	if ndp.gatewayMAC != "" && ndp.gatewayMAC != networks.gatewayMAC {
		networks.covered = nil // the devices here were not asked over IPv6
	}
	if ndp.err != nil {
		logging.GetLogger().Warn("Cannot tell which IPv6 devices are there, so no device counts as missed",
			"error", ndp.err)
		networks.covered = nil
	}

	d.mu.Lock()
	if d.startOver {
		d.mu.Unlock()
		return false
	}
	d.judgeNetwork(networks, gateway, began)
	if networks.gatewayMAC == "" || d.contested(gateway) {
		if mac := d.gatewayHere(networks, gateway, began); mac != networks.gatewayMAC {
			networks.gatewayMAC, networks.covered = mac, nil
		}
	}
	present := make(map[string]bool)
	heard := d.mergeARPResults(began, present)
	d.mergeLLDPResults()
	d.mergeCDPResults()
	d.mergeEDPResults()
	for _, address := range d.neighborsHere(networks.scopes) {
		present[address] = true
	}
	d.notePresent(present)
	overIPv6 := d.mergeNDPNeighbors(ndp.neighbors)
	d.mergeMDNSNames()
	d.expireStaleDevices() // Remove old devices to prevent unbounded growth (fixes #829)
	d.detectDuplicateIPs()
	d.ensureVendorInfo()
	d.computeDisplayNames()

	// Copy devices for persistence (must be done under lock)
	sweep := discovery.DeviceSweep{
		At: time.Now(), Heard: hearings(heard, overIPv6),
		Covered: networks.covered, NotAsked: append(d.arpScanner.addressesNotAsked(), ndp.notAsked...),
		LinkLocalGone: ndp.linkLocalGone, AskedIPv6: ndp.asked,
		NoSNMP: d.arpScanner.noSNMP(),
	}
	// Counted back from now: the clock may have been set since.
	place := discovery.Place{Since: sweep.At.Add(-time.Since(d.hereSince)), Missed: d.missedGateway(networks)}
	for device := range heard {
		place.Network = networks.of(device.IP)
		device.Place = place
	}
	dbWriter := d.dbWriter
	if dbWriter != nil {
		sweep.Devices = slices.Collect(maps.Values(d.devices))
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
	return true
}

// hearings says how each device was heard. overIPv4 is true for one that answered SNMP only,
// overIPv6 has the IPv6 addresses of a device.
func hearings(
	overIPv4 map[*DiscoveredDevice]bool, overIPv6 map[*DiscoveredDevice][]string,
) map[*DiscoveredDevice]discovery.Hearing {
	heard := make(map[*DiscoveredDevice]discovery.Hearing, len(overIPv4))
	for device, snmpOnly := range overIPv4 {
		heard[device] = discovery.Hearing{SNMPOnly: snmpOnly, IPv6: overIPv6[device]}
	}
	for device, addresses := range overIPv6 {
		if _, alsoOverIPv4 := overIPv4[device]; !alsoOverIPv4 {
			heard[device] = discovery.Hearing{IPv6Only: true, IPv6: addresses}
		}
	}
	return heard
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

// mergeARPResults merges the entries of the ARP scan that began at began into devices,
// and returns the devices that the sweep heard, each with whether it answered SNMP only.
// It adds the addresses at which they are to present. Must be called with mu held.
func (d *DeviceDiscovery) mergeARPResults(began time.Time, present map[string]bool) map[*DiscoveredDevice]bool {
	heard := make(map[*DiscoveredDevice]bool)
	var own []string // the table has them as set by hand
	for _, ip := range ownAddresses() {
		own = append(own, ip.String())
	}
	for _, arp := range d.arpScanner.GetEntries() {
		if arp.LastSeen.IsZero() {
			continue // a neighbour of before; the device may be gone
		}
		mac := arp.MAC
		d.changeHolder(arp.IP, mac, began)
		// Use IP as key for PING_ONLY entries (no MAC available)
		key := mac
		if key == "" {
			key = "ip:" + arp.IP
		}

		device, exists := d.devices[key]
		if !exists || mac == "" && !d.heardAtAddress(device) { // another network's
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
		if arp.Hostname != "" && !d.contested(arp.IP) {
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
		if d.arpScanner.wasHeard(arp) || slices.Contains(own, arp.IP) {
			present[arp.IP] = true
		}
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

		d.mergeNeighbor(device, MethodLLDP, lldp.SystemName, lldp.ManagementAddress, lldp.LastSeen)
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

		d.mergeNeighbor(device, MethodCDP, cdp.DeviceID, cdp.ManagementAddress, cdp.LastSeen)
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
		d.mergeNeighbor(device, MethodEDP, hostname, edp.ManagementAddress, edp.LastSeen)
	}
}

// mergeNeighbor records that a neighbor's frame was heard at heard, and takes the
// name and address from it that the device does not have yet. Must be called with mu held.
func (d *DeviceDiscovery) mergeNeighbor(
	device *DiscoveredDevice, method Method, hostname, address string, heard time.Time,
) {
	if device.Hostname == "" {
		device.Hostname = hostname
	}
	if device.IP == "" {
		device.IP = address
	}
	device.LastSeen = discovery.LastHeard(device.LastSeen, heard, time.Now())
	d.announced[device.MAC] = address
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
		if device.MAC == "" || len(macs) == 0 || !d.heardAtAddress(device) {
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
