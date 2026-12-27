package enumerate

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// Scan performs an active ARP scan of the network.
func (s *ARPScanner) Scan(ctx context.Context) error {
	s.mu.Lock()
	if s.scanning {
		s.mu.Unlock()
		return errors.New("scan already in progress")
	}
	s.scanning = true
	s.swept, s.whole, s.doubtful = make(map[string]bool), nil, nil
	targetNetworks := s.targetNetworks // Copy while holding lock
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		s.scanning = false
		s.lastScan = time.Now()
		s.mu.Unlock()
	}()

	// Get subnet info
	subnet, localIP, err := s.ownSubnet()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, s.scanTime(subnet, targetNetworks))
	defer cancel()
	return s.scanNetworks(ctx, subnet, localIP, targetNetworks)
}

const (
	addressTime = 30 * time.Second
	addressPoll = 500 * time.Millisecond
)

// awaitAddress waits until the interface has an address, for as long as DHCP usually
// takes after the link has come up. Without one, the sweep that follows says so.
func (s *ARPScanner) awaitAddress(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, addressTime)
	defer cancel()
	for {
		if _, _, err := s.ownSubnet(); err == nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(addressPoll):
		}
	}
}

// scanNetworks sweeps subnet, in which this computer has localIP, and the target
// networks, and keeps what it heard. If ctx's time runs out, it keeps what it heard
// until then.
func (s *ARPScanner) scanNetworks(
	ctx context.Context, subnet *net.IPNet, localIP net.IP, targetNetworks []*net.IPNet,
) error {
	s.mu.Lock()
	s.subnet = subnet
	s.localIP = localIP
	iface := s.interfaceName
	s.mu.Unlock()

	var targetSwept []PingResult
	var err error
	heard := s.neighboursHeardDuring(func() {
		pingCtx, cancel := forPings(ctx)
		defer cancel()
		targetSwept, err = s.sweepNetworks(pingCtx, subnet, targetNetworks)
	})
	if err != nil {
		return err
	}

	// Read ARP table (will include entries from all scanned subnets)
	entries, readErr := s.settledNeighbours(ctx)
	if resolvesNeighbours(iface) {
		s.noteNeighbourTable(ctx, entries, readErr, ownAddresses())
	}
	s.markHeard(entries, time.Now())
	entries = oneForEachAddress(append(entries, heard...))
	if errors.Is(ctx.Err(), context.Canceled) {
		s.mu.Lock()
		s.whole = nil // nobody waited for the devices that ignore ping
		s.mu.Unlock()
	}

	// Mark ARP entries based on whether they're in the primary subnet
	// Note: ARP can capture entries from target networks if they're routed through us
	for _, entry := range entries {
		entry.IsLocal = subnet.Contains(net.ParseIP(entry.IP))
	}

	// Merge ping responders that aren't in ARP table (remote subnets)
	s.mu.RLock()
	var responders []string
	for ip, answered := range s.swept {
		if answered {
			responders = append(responders, ip)
		}
	}
	s.mu.RUnlock()

	// Create a map of existing IPs from ARP
	existingIPs := make(map[string]bool)
	for _, entry := range entries {
		existingIPs[entry.IP] = true
	}

	// Add ping responders not in ARP table
	// These could be local (in primary subnet) or from additional/extended subnets
	for _, ip := range responders {
		if !existingIPs[ip] {
			entries = append(entries, &ARPEntry{
				IP:       ip,
				MAC:      "", // No MAC - either not in ARP cache or remote host
				State:    "PING_ONLY",
				LastSeen: time.Now(),
				IsLocal:  subnet.Contains(net.ParseIP(ip)), // Only primary subnet is "local"
			})
		}
	}

	entries = append(entries, s.probeSilentTargets(ctx, targetSwept, targetNetworks, existingIPs)...)

	// Enrich entries with OUI lookup and hostname resolution
	s.enrichEntries(ctx, entries)

	return nil
}

// sweepNetworks ping-sweeps the primary subnet and then each target network,
// records how much of each it covered, and returns the target networks'
// results. A sweep that fails after its retries is logged and skipped: the
// ARP table still answers for the primary subnet. Once ctx's time has run out,
// the networks that are left are recorded as unfinished and the next sweep starts
// with them. Only a stop is an error.
func (s *ARPScanner) sweepNetworks(
	ctx context.Context, subnet *net.IPNet, targetNetworks []*net.IPNet,
) ([]PingResult, error) {
	covered := make(map[*net.IPNet]SweepCoverage, len(targetNetworks)+1)
	// Note: ping sweep may fail without CAP_NET_RAW - continue with ARP table
	_, covered[subnet] = s.sweepNetwork(ctx, subnet)

	var targetSwept []PingResult
	var finished, cut, notStarted []*net.IPNet
	for _, target := range s.inTurn(targetNetworks) {
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil, fmt.Errorf("ping sweep cancelled: %w", ctx.Err())
		}
		if ctx.Err() != nil {
			covered[target] = SweepCoverage{Subnet: target.String(), Total: hostsIn(target), Unfinished: true}
			notStarted = append(notStarted, target)
			continue
		}
		var swept []PingResult
		swept, covered[target] = s.sweepNetwork(ctx, target)
		targetSwept = append(targetSwept, swept...)
		if covered[target].Unfinished {
			cut = append(cut, target)
		} else {
			finished = append(finished, target)
		}
	}

	if errors.Is(ctx.Err(), context.Canceled) {
		return targetSwept, nil // it says nothing about the networks
	}

	coverage := []SweepCoverage{covered[subnet]}
	for _, target := range targetNetworks {
		coverage = append(coverage, covered[target])
	}
	s.mu.Lock()
	s.coverage = coverage
	s.turns = nil
	// The one that was cut short gets the most time next. If it was the first, it had
	// that already and does not fit: the others come before it.
	order := slices.Concat(cut, notStarted, finished)
	if len(finished) == 0 {
		order = slices.Concat(notStarted, cut)
	}
	for _, target := range order {
		s.turns = append(s.turns, target.String())
	}
	s.mu.Unlock()
	return targetSwept, nil
}

// sweepNetwork ping-sweeps one network, with retries.
func (s *ARPScanner) sweepNetwork(ctx context.Context, subnet *net.IPNet) ([]PingResult, SweepCoverage) {
	var swept []PingResult
	covered := SweepCoverage{Subnet: subnet.String(), Total: hostsIn(subnet)}
	result := discovery.RetryWithBackoff(ctx, discovery.NetworkRetryConfig(), func() error {
		var sweepErr error
		swept, covered, sweepErr = s.pingSweep(ctx, subnet)
		return sweepErr
	})
	if result.Successful {
		return swept, covered
	}
	covered.Unfinished = ctx.Err() != nil
	logging.GetLogger().WarnContext(ctx, "Ping sweep of a network did not finish",
		"subnet", subnet,
		"attempts", result.Attempts,
		"duration", result.TotalTime,
		"error", result.LastError)
	return swept, covered
}

// inTurn is targets in the order to sweep them: those the last sweep had no time for
// first. A network that is new since then has had no turn either.
func (s *ARPScanner) inTurn(targets []*net.IPNet) []*net.IPNet {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.SortedStableFunc(slices.Values(targets), func(a, b *net.IPNet) int {
		return cmp.Compare(slices.Index(s.turns, a.String()), slices.Index(s.turns, b.String()))
	})
}

// pingSweep sends ICMP echo requests to the hosts of subnet using raw sockets,
// and reports how much of subnet that covered; a failed sweep covered nothing.
// A subnet wider than the per-sweep host cap is swept in the /24s planSweep
// picks for it, so successive sweeps rotate through it (seed#2832).
func (s *ARPScanner) pingSweep(ctx context.Context, subnet *net.IPNet) ([]PingResult, SweepCoverage, error) {
	target, ok := ipv4Prefix(subnet)
	if !ok || target.Bits() >= cidrMask24 {
		return s.pingSweepChunk(ctx, subnet)
	}

	maxHosts := s.GetMaxHostsPerSubnet()
	s.mu.Lock()
	evidence := slices.Clone(s.evidence)
	for ip := range s.entries {
		if addr, err := netip.ParseAddr(ip); err == nil && !slices.Contains(evidence, addr) {
			evidence = append(evidence, addr)
		}
	}
	if s.localIP != nil {
		if local, valid := netip.AddrFromSlice(s.localIP.To4()); valid {
			evidence = append(evidence, local)
		}
	}
	if s.rotations == nil {
		s.rotations = make(map[netip.Prefix]*rotation)
	}
	turn := s.rotations[target]
	if turn == nil {
		turn = &rotation{}
		s.rotations[target] = turn
	}
	plan := turn.planSweep(target, evidence, maxHosts)
	s.mu.Unlock()
	coverage := plan.coverage(target)

	logging.GetLogger().InfoContext(ctx, "Sweeping part of a target network wider than one sweep",
		"subnet", target.String(),
		"blocks", len(plan.blocks),
		"firstHostsOnly", plan.probe,
		"maxHosts", maxHosts)

	hosts := plan.hosts()
	ips := make([]net.IP, 0, len(hosts))
	for _, host := range hosts {
		ips = append(ips, host.AsSlice())
	}
	results, err := s.pingHosts(ctx, ips)
	if err != nil {
		coverage.Swept = 0
		return nil, coverage, err
	}

	s.mu.Lock()
	turn.commit(target, plan)
	if !plan.probe {
		s.whole = append(s.whole, plan.blocks...)
	}
	s.mu.Unlock()
	return results, coverage, nil
}

// pingSweepChunk scans a single /24 or smaller subnet chunk, all of it.
func (s *ARPScanner) pingSweepChunk(ctx context.Context, subnet *net.IPNet) ([]PingResult, SweepCoverage, error) {
	ones, bits := subnet.Mask.Size()
	numHosts := 1<<(bits-ones) - subnetExcludeCount // Exclude network and broadcast

	// Generate host IPs
	baseIP := subnet.IP.Mask(subnet.Mask).To4()
	if baseIP == nil {
		return nil, SweepCoverage{Subnet: subnet.String()}, errors.New("invalid subnet")
	}

	var ips []net.IP
	for i := 1; i <= numHosts; i++ {
		if ip := incrementIP(baseIP, i); ip != nil {
			ips = append(ips, ip)
		}
	}
	coverage := SweepCoverage{Subnet: (&net.IPNet{IP: baseIP, Mask: subnet.Mask}).String(), Total: len(ips)}
	results, err := s.pingHosts(ctx, ips)
	if err != nil {
		return nil, coverage, err
	}
	coverage.Swept = coverage.Total
	if prefix, ok := ipv4Prefix(subnet); ok {
		s.mu.Lock()
		s.whole = append(s.whole, prefix)
		s.mu.Unlock()
	}
	return results, coverage, nil
}

// pingHosts pings ips, skipping this host's own address, records who answered
// and returns every result.
func (s *ARPScanner) pingHosts(ctx context.Context, ips []net.IP) ([]PingResult, error) {
	ips = slices.DeleteFunc(ips, func(ip net.IP) bool { return ip.Equal(s.localIP) })

	results, err := s.echo(ctx, ips)
	if err != nil {
		return nil, err
	}
	stopped := ctx.Err() // some were not asked, so the subnet was not swept

	// Store results and track responders
	s.mu.Lock()
	if s.pingResults == nil {
		s.pingResults = make(map[string]PingResult)
	}
	for _, result := range results {
		if result.IP == "" {
			continue
		}
		s.swept[result.IP] = result.Reachable
		s.pingResults[result.IP] = result
	}
	s.mu.Unlock()

	return results, stopped
}

// echoAll pings ips over the scanner's socket, which it opens the first time. The
// result of an address that was not asked is empty.
func (s *ARPScanner) echoAll(ctx context.Context, ips []net.IP) ([]PingResult, error) {
	s.mu.Lock() // fixes #822 - check under lock
	if s.pinger == nil {
		pinger, err := NewICMPPinger(pingTimeout)
		if err != nil {
			s.pingerErr = err
			s.mu.Unlock()
			logging.GetLogger().WarnContext(ctx, "Failed to create ICMP pinger", "error", err)
			return nil, err
		}
		s.pinger = pinger
	}
	s.pingerErr = nil
	pinger := s.pinger
	s.mu.Unlock()
	return pinger.PingSweep(ctx, ips, pingSweepWorkers), nil
}

// parseStored is the set of the addresses that list gives. Without them the probe knows
// no order between the silent addresses, and still asks each in its turn.
func parseStored(ctx context.Context, list func(context.Context) ([]string, error)) map[netip.Addr]bool {
	stored := map[netip.Addr]bool{}
	addresses, err := list(context.WithoutCancel(ctx))
	if err != nil {
		logging.GetLogger().
			WarnContext(ctx, "Cannot read the stored devices, so none is asked for SNMP first", "error", err)
	}
	for _, address := range addresses {
		if addr, parseErr := netip.ParseAddr(address); parseErr == nil {
			stored[addr] = true
		}
	}
	return stored
}

// probeSilentTargets asks the swept target-network addresses that answered no
// echo for SNMP, recording what the probe did (seed#2449).
func (s *ARPScanner) probeSilentTargets(
	ctx context.Context, swept []PingResult, targets []*net.IPNet, known map[string]bool,
) []*ARPEntry {
	s.mu.RLock()
	prober, storedAddresses := s.snmpProber, s.storedAddresses
	s.mu.RUnlock()

	silent := silentTargets(swept, targets, known)
	var (
		found    []*ARPEntry
		notAsked []netip.Addr
	)
	report := SNMPProbeReport{Silent: len(silent), Skipped: "no SNMP credential source"}
	if prober != nil {
		stored := map[netip.Addr]bool{}
		if storedAddresses != nil && len(silent) > snmpProbeMaxHosts {
			stored = parseStored(ctx, storedAddresses)
		}
		found, notAsked, report = prober.probe(ctx, silent, stored)
	}

	s.mu.Lock()
	s.snmpProbe, s.notAsked = report, nil
	for _, addr := range notAsked {
		s.notAsked = append(s.notAsked, addr.String())
	}
	s.mu.Unlock()
	return found
}
