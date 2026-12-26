package enumerate

// snmpsweep.go finds the hosts of a target network that the ping sweep cannot:
// a routed device that filters ICMP but answers SNMP (seed#2449). Off-link,
// the ARP table holds only the next hop, so a host that drops the echo request
// is invisible to everything else the sweep does.
//
// The probe is bounded three ways, because it puts the operator's stored
// credentials on the wire towards addresses nobody has seen answer anything:
// it only asks addresses inside the swept target networks, it asks at most
// snmpProbeMaxHosts of them per sweep, and it starts no more than one every
// snmpProbeInterval.

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/protocols/snmp"
)

const (
	// snmpProbeMaxHosts caps the silent addresses one sweep asks: one /24's
	// worth, the same budget the ping sweep spends per target network.
	snmpProbeMaxHosts = DefaultMaxHostsPerSubnet
	// snmpProbeOtherHosts of them are kept for addresses that no stored device has.
	snmpProbeOtherHosts = 64
	// snmpProbeInterval spaces probe starts, holding the sweep to 50
	// requests a second per credential however many addresses are silent.
	snmpProbeInterval = 20 * time.Millisecond
	// snmpProbeWorkers bounds the probes in flight while one waits out its
	// timeout.
	snmpProbeWorkers = 16
	// snmpProbeTimeout is how long one credential waits for a reply. An
	// address that answered no echo is usually empty, and the configured
	// polling timeout (5 s, with retries) would hold a sweep for minutes.
	snmpProbeTimeout = time.Second
)

// stateSNMPOnly marks an entry found only by the SNMP probe, the counterpart
// of PING_ONLY.
const stateSNMPOnly = "SNMP_ONLY"

// nobodyToAskWith is the reason when nobody can be asked, now or next time.
const nobodyToAskWith = "the credential vault holds no SNMP credential"

// SNMPProbeReport says what the last sweep's SNMP probe of silent addresses
// did, so an operator can tell "nothing answered" from "nothing was asked".
type SNMPProbeReport struct {
	// Silent is how many target-network addresses answered no echo.
	Silent int `json:"silent"`
	// Tried is how many of them were asked; fewer than Silent when the
	// per-sweep cap cut the list short.
	Tried int `json:"tried"`
	// Answered is how many replied with their system group.
	Answered int `json:"answered"`
	// Skipped names why nothing was asked, empty when the probe ran.
	Skipped string `json:"skipped,omitempty"`
}

// systemQuery is snmp.GetSystemInfo, held as a field so tests can answer for
// a device.
type systemQuery func(context.Context, string, *snmp.Session) (*snmp.SystemInfo, snmp.CredentialRef, error)

// snmpProber asks silent addresses for their SNMP system group with the
// vault's credentials.
type snmpProber struct {
	creds    discovery.SNMPCredentialProvider
	query    systemQuery
	interval time.Duration
	turns    turns[netip.Addr]
}

// probe asks each address, at most snmpProbeMaxHosts of them. It returns an entry for
// every one that answered, and those whose silence says nothing, as they were not asked
// with every credential. With no credential there is nobody to ask, now or next time, so
// none is returned as not asked.
func (p *snmpProber) probe(
	ctx context.Context, silent []netip.Addr, stored map[netip.Addr]bool,
) ([]*ARPEntry, []netip.Addr, SNMPProbeReport) {
	report := SNMPProbeReport{Silent: len(silent)}
	if len(silent) == 0 {
		return nil, nil, report
	}
	// Whether there is anybody to ask with has to be known even when the time is up.
	session, err := p.creds.SNMPSession(context.WithoutCancel(ctx))
	if err != nil {
		report.Skipped = "credentials unresolved: " + err.Error()
		return nil, silent, report
	}
	if len(session.Communities) == 0 && len(session.V3Credentials) == 0 {
		report.Skipped = nobodyToAskWith
		return nil, nil, report
	}
	session.Timeout = snmpProbeTimeout
	session.Retries = 0

	found, finished := p.ask(ctx, p.next(silent, stored), session, &report)
	logging.GetLogger().InfoContext(ctx, "Probed silent target-network addresses over SNMP",
		"silent", report.Silent, "tried", report.Tried, "answered", report.Answered)
	if session.Incomplete {
		return found, silent, report
	}
	notAsked := slices.DeleteFunc(slices.Clone(silent), func(addr netip.Addr) bool { return finished[addr] })
	return found, notAsked, report
}

// ask asks addrs one after the other until ctx ends. It returns an entry for every one
// that answered, and those whose question was finished.
func (p *snmpProber) ask(
	ctx context.Context, addrs []netip.Addr, session *snmp.Session, report *SNMPProbeReport,
) ([]*ARPEntry, map[netip.Addr]bool) {
	var (
		mu    sync.Mutex
		found []*ARPEntry
		wg    sync.WaitGroup
	)
	finished := map[netip.Addr]bool{}
	slots := make(chan struct{}, snmpProbeWorkers)
	pace := time.NewTicker(p.interval)
	defer pace.Stop()

	for i, addr := range addrs {
		if i > 0 {
			select {
			case <-ctx.Done():
			case <-pace.C:
			}
		}
		select {
		case <-ctx.Done():
		case slots <- struct{}{}:
		}
		if ctx.Err() != nil {
			break
		}
		report.Tried++
		p.turns.took(addr)
		wg.Go(func() {
			defer func() { <-slots }()
			info, _, queryErr := p.query(ctx, addr.String(), session)
			mu.Lock()
			defer mu.Unlock()
			// The end of the scan may have cut a question short.
			if queryErr == nil || ctx.Err() == nil {
				finished[addr] = true
			}
			if queryErr != nil {
				return
			}
			found = append(found, &ARPEntry{
				IP:       addr.String(),
				Hostname: info.SysName,
				State:    stateSNMPOnly,
				LastSeen: time.Now(),
			})
		})
	}
	wg.Wait()
	p.turns.ended(addrs[:report.Tried], finished)
	report.Answered = len(found)
	return found, finished
}

// next is whom to ask now: the addresses of stored devices first, as the clean-up counts
// their silence, but snmpProbeOtherHosts places are for the others, or a new device in a
// large network would never be found. What one group leaves the other gets. In each,
// those asked longest ago come first, so that everybody has a turn; so they do in the
// result, for a scan whose time runs out.
func (p *snmpProber) next(silent []netip.Addr, stored map[netip.Addr]bool) []netip.Addr {
	var known, others []netip.Addr
	for _, addr := range silent {
		if stored[addr] {
			known = append(known, addr)
		} else {
			others = append(others, addr)
		}
	}
	slices.SortStableFunc(known, p.turns.longestAgo)
	slices.SortStableFunc(others, p.turns.longestAgo)
	known = known[:min(len(known), snmpProbeMaxHosts-min(len(others), snmpProbeOtherHosts))]
	others = others[:min(len(others), snmpProbeMaxHosts-len(known))]
	next := slices.Concat(known, others)
	slices.SortStableFunc(next, p.turns.longestAgo)
	return next
}

// silentTargets returns the swept target-network addresses that answered no
// echo and are not already known from the neighbour table, in sweep order.
func silentTargets(swept []PingResult, targets []*net.IPNet, known map[string]bool) []netip.Addr {
	prefixes := make([]netip.Prefix, 0, len(targets))
	for _, target := range targets {
		if prefix, ok := ipv4Prefix(target); ok {
			prefixes = append(prefixes, prefix)
		}
	}

	var silent []netip.Addr
	seen := make(map[netip.Addr]bool)
	for _, result := range swept {
		if result.Reachable || known[result.IP] {
			continue
		}
		addr, err := netip.ParseAddr(result.IP)
		if err != nil || seen[addr] || !containsAddr(prefixes, addr) {
			continue
		}
		seen[addr] = true
		silent = append(silent, addr)
	}
	return silent
}

func containsAddr(prefixes []netip.Prefix, addr netip.Addr) bool {
	for _, prefix := range prefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}
