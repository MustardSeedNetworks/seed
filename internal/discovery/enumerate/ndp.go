package enumerate

import (
	"context"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"runtime"
	"slices"
	"time"

	"golang.org/x/net/ipv6"

	"github.com/MustardSeedNetworks/seed/internal/netif/egress"
)

// NDPNeighbor is a device on this link at one of its IPv6 addresses.
type NDPNeighbor struct {
	IPv6     string
	MAC      string // "" if the system does not know it
	IsRouter bool
	State    string    // REACHABLE, STALE, ...
	LastSeen time.Time // the zero time if the sweep did not hear it
}

const (
	// ndpAskMax caps how many addresses one sweep asks. The rest has its turn next time.
	ndpAskMax = 1024
	ndpPace   = 5 * time.Millisecond
	// ndpSettleMax is counted from the last question. macOS and Linux have given up on
	// an address that does not answer after 9 s: 5 s in DELAY and three requests.
	ndpSettleMax = 12 * time.Second
	ndpPoll      = time.Second
	// discardPort is where nobody listens. The datagram only makes the system find out
	// whether the address is there.
	discardPort = 9
)

// NDPScanner finds out which IPv6 neighbours are there. The system keeps an address long
// after its device has gone, and does not ask on its own whether one that is idle is
// still there, so the scanner makes it ask.
type NDPScanner struct {
	read     func(iface string) ([]NDPNeighbor, error)
	ask      func(iface string, addr netip.Addr) error
	prefixes func(iface string) []netip.Prefix // our own addresses there with their ranges
	pace     time.Duration
	turns    turns
}

// NewNDPScanner creates a scanner.
func NewNDPScanner() *NDPScanner {
	return &NDPScanner{
		read: readNDPTable,
		ask: func(iface string, addr netip.Addr) error {
			return sendEmpty(iface, addr, discardPort)
		},
		prefixes: interfacePrefixes,
		pace:     ndpPace,
	}
}

// ndpSweep is what one sweep found out.
type ndpSweep struct {
	// neighbors are the addresses in the table, without those found to be gone.
	neighbors []NDPNeighbor
	// notAsked are the MAC addresses of devices that were not heard, and whose silence
	// says nothing, as one of their addresses could not be asked.
	notAsked []string
	// err is set if the table could not be read. Nobody's silence says anything then.
	err error
}

// sweep asks every neighbour on an interface that the system has not confirmed, and waits
// until it knows about them. If ctx ends, the others count as not asked.
func (ns *NDPScanner) sweep(ctx context.Context, iface string) ndpSweep {
	s := ndpQuestions{
		own: ns.prefixes(iface), known: map[ndpEntry]NDPNeighbor{}, states: map[netip.Addr]string{},
		open: map[ndpEntry]bool{}, gone: map[ndpEntry]bool{}, asked: map[netip.Addr]bool{},
	}
	read := func() bool {
		table, err := ns.read(iface)
		if err != nil {
			s.err = fmt.Errorf("read the IPv6 neighbours: %w", err)
			return false
		}
		s.note(table, time.Now())
		return true
	}
	if !read() {
		return ndpSweep{err: s.err}
	}

	pace, poll := time.NewTicker(ns.pace), time.NewTicker(ndpPoll)
	defer pace.Stop()
	defer poll.Stop()
	next := s.next(&ns.turns)
	defer func() { ns.turns.forget(s.states) }()
	settled := time.Now().Add(ndpSettleMax)
	for len(next) > 0 || s.settling() && time.Now().Before(settled) {
		sending := pace.C
		if len(next) == 0 {
			sending = nil
		}
		select {
		case <-ctx.Done():
			return s.result(s.sameLink(ns.prefixes(iface)))
		case <-poll.C:
			if !s.sameLink(ns.prefixes(iface)) {
				return s.result(false)
			}
			if !read() {
				return ndpSweep{err: s.err}
			}
		case <-sending:
			addr := next[0]
			next = next[1:]
			ns.turns.took(addr)
			s.asked[addr] = ns.ask(iface, addr) == nil
			settled = time.Now().Add(ndpSettleMax)
		}
	}
	return s.result(s.sameLink(ns.prefixes(iface)))
}

// ndpEntry is an address and the device that has it.
type ndpEntry struct {
	addr netip.Addr
	mac  string
}

// ndpQuestions is the state of one sweep.
type ndpQuestions struct {
	own    []netip.Prefix
	known  map[ndpEntry]NDPNeighbor // as listed last, and when it was heard
	open   map[ndpEntry]bool        // whose silence says nothing yet
	gone   map[ndpEntry]bool        // on which the system gave up
	states map[netip.Addr]string    // as listed last
	asked  map[netip.Addr]bool
	err    error
}

// note takes in the table as read at now.
func (s *ndpQuestions) note(table []NDPNeighbor, now time.Time) {
	listed, states := make(map[ndpEntry]bool, len(table)), make(map[netip.Addr]string, len(table))
	for _, n := range table {
		addr, err := netip.ParseAddr(n.IPv6)
		if err != nil {
			continue
		}
		states[addr] = n.State
		mine := slices.ContainsFunc(s.own, func(p netip.Prefix) bool { return p.Addr() == addr })
		n.MAC = normalizeMac(n.MAC)
		if mine || addr.IsMulticast() || n.MAC == "" || !mayBeThere(n.State) {
			continue
		}
		e := ndpEntry{addr, n.MAC}
		listed[e] = true
		delete(s.gone, e)
		n.LastSeen = s.known[e].LastSeen
		// Nobody has to be there for a PERMANENT entry, which somebody made by hand.
		// It counts all the same, as in the ARP table: rather keep a device than
		// delete one that is there.
		if n.State == neighReachable || n.State == neighPermanent {
			n.LastSeen = now
			delete(s.open, e)
		} else if n.LastSeen.IsZero() {
			s.open[e] = true
		}
		s.known[e] = n
	}
	for e := range s.open {
		if s.asked[e.addr] && !listed[e] && s.gaveUp(e.addr, states) {
			delete(s.open, e)
			delete(s.known, e)
			s.gone[e] = true
		}
	}
	maps.Copy(s.states, states)
}

// gaveUp reports whether the system asked an address and got no answer. An entry can also
// be missing because somebody emptied the table, or the link went down; the system was
// not asking then. Windows lists an address on which it gave up, and calls it PROBE from
// the question on, so there a missing entry says nothing.
func (s *ndpQuestions) gaveUp(addr netip.Addr, states map[netip.Addr]string) bool {
	if state, listed := states[addr]; listed {
		return state == neighFailed
	}
	return runtime.GOOS != "windows" && s.states[addr] == neighProbe
}

// sameLink reports whether the interface still has all the addresses it had.
func (s *ndpQuestions) sameLink(own []netip.Prefix) bool {
	return !slices.ContainsFunc(s.own, func(p netip.Prefix) bool { return !slices.Contains(own, p) })
}

// mayBeThere reports whether the system has not given up on an entry. UNKNOWN is one
// whose state it did not tell.
func mayBeThere(state string) bool {
	switch state {
	case neighReachable, neighStale, neighDelay, neighProbe, neighPermanent, neighUnknown:
		return true
	default:
		return false
	}
}

// next is whom to ask: those asked longest ago first. The ranges of our own addresses do
// not tell who is on the link, as an address from DHCPv6 has a range of its own. For one
// that is not, the system asks the gateway instead, and its entry stays as it is.
func (s *ndpQuestions) next(turns *turns) []netip.Addr {
	next := map[netip.Addr]bool{}
	for e := range s.open {
		next[e.addr] = true
	}
	order := slices.SortedFunc(maps.Keys(next), turns.longestAgo)
	return order[:min(len(order), ndpAskMax)]
}

// settling reports whether the system is still finding out about an address asked.
func (s *ndpQuestions) settling() bool {
	for e := range s.open {
		if s.asked[e.addr] {
			return true
		}
	}
	return false
}

// result is what was found out. If the link did not stay the same, nobody's silence says
// anything: the questions may not have reached it.
func (s *ndpQuestions) result(sameLink bool) ndpSweep {
	if !sameLink {
		maps.Copy(s.open, s.gone)
	}
	out := ndpSweep{neighbors: slices.Collect(maps.Values(s.known))}
	heard := map[string]bool{}
	for _, n := range out.neighbors {
		if !n.LastSeen.IsZero() {
			heard[n.MAC] = true
		}
	}
	for e := range s.open {
		if !heard[e.mac] && !slices.Contains(out.notAsked, e.mac) {
			out.notAsked = append(out.notAsked, e.mac)
		}
	}
	return out
}

// interfacePrefixes are our own IPv6 addresses on an interface, with their ranges. One
// without a link has none.
func interfacePrefixes(name string) []netip.Prefix {
	iface, err := net.InterfaceByName(name)
	if err != nil || iface.Flags&net.FlagRunning == 0 {
		return nil
	}
	addrs, err := iface.Addrs()
	if err != nil {
		return nil
	}
	var prefixes []netip.Prefix
	for _, addr := range addrs {
		prefix, parseErr := netip.ParsePrefix(addr.String())
		if parseErr == nil && prefix.Addr().Is6() && !prefix.Addr().Is4In6() {
			prefixes = append(prefixes, prefix)
		}
	}
	return prefixes
}

// sendEmpty sends a datagram without content through the interface. No router passes it
// on: the address may not be on the link.
func sendEmpty(iface string, addr netip.Addr, port uint16) error {
	if addr.IsLinkLocalUnicast() {
		addr = addr.WithZone(iface)
	}
	dialer := net.Dialer{Control: egress.Control(iface)}
	conn, err := dialer.Dial("udp6", netip.AddrPortFrom(addr, port).String())
	if err != nil {
		return err
	}
	defer conn.Close()
	if err = ipv6.NewConn(conn).SetHopLimit(1); err != nil {
		return err
	}
	_, err = conn.Write(nil)
	return err
}
