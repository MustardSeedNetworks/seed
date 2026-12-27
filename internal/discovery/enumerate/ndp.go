package enumerate

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"runtime"
	"slices"
	"time"

	"golang.org/x/net/ipv6"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/logging"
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
	read func(iface string) ([]NDPNeighbor, error)
	ask  func(iface string, addr netip.Addr) (ndpQuestion, error)
	// everybody asks all devices on the link at once, and returns the addresses that answer.
	everybody   func(ctx context.Context, iface string, own []netip.Prefix) ([]netip.Addr, error)
	prefixes    func(iface string) []netip.Prefix // our own addresses there with their ranges
	pace        time.Duration
	turns       turns[netip.Addr]
	deviceTurns turns[string]
	leftOvers   leftOvers[ndpEntry]
}

// NewNDPScanner creates a scanner.
func NewNDPScanner() *NDPScanner {
	return &NDPScanner{
		read: readNDPTable,
		ask: func(iface string, addr netip.Addr) (ndpQuestion, error) {
			conn, err := sendEmpty(iface, addr, discardPort)
			if err != nil {
				return ndpQuestion{}, err
			}
			return newNDPQuestion(conn), nil
		},
		everybody: askEverybody,
		prefixes:  interfacePrefixes,
		pace:      ndpPace,
	}
}

// noteLeftOvers notes which entries are there now.
func (ns *NDPScanner) noteLeftOvers(iface string) {
	ns.leftOvers.note(func() (map[ndpEntry]bool, error) {
		table, err := ns.read(iface)
		left := make(map[ndpEntry]bool)
		for _, n := range table {
			if addr, parseErr := netip.ParseAddr(n.IPv6); parseErr == nil && n.State == neighReachable {
				left[ndpEntry{addr, normalizeMac(n.MAC)}] = true
			}
		}
		return left, err
	})
}

// ndpQuestion is a datagram that was sent.
type ndpQuestion struct {
	// gaveUp reports whether the system told the sender that nobody is there. Only macOS
	// needs it: it does not list an address that it never resolved.
	gaveUp func() bool
	end    func()
}

var errNotAllKnown = errors.New("a device that answered has no MAC address in this computer's table")

// ndpSweep is what one sweep found out.
type ndpSweep struct {
	// neighbors are the addresses in the table, without those found to be gone.
	neighbors []NDPNeighbor
	// notAsked are the MAC addresses of devices that were not heard, and whose silence
	// says nothing, as one of their addresses could not be asked.
	notAsked []string
	// linkLocalGone are those of the other silent ones on whose link-local addresses the
	// system gave up. A device can leave its other addresses while it is here. If another
	// device answers at a link-local one, either can have it.
	linkLocalGone []string
	// asked are the stored addresses that had their turn.
	asked []discovery.IPv6Address
	// gatewayMAC tells the site whose devices were asked, "" if all were.
	gatewayMAC string
	// err is set if the table could not be read, or somebody who is there was not asked
	// who it is. Nobody's silence says anything then.
	err error
}

// sweep asks every neighbour on an interface that the system has not confirmed, and waits
// until it knows about them. It also asks the addresses that stored lists, if it is set:
// the system does not ask one again on which it gave up, and knows none after a restart.
// One echo request to all finds devices that nobody remembers.
// If ctx ends, the others count as not asked.
func (ns *NDPScanner) sweep(
	ctx context.Context, iface string, stored func(context.Context) ([]discovery.IPv6Address, error),
) ndpSweep {
	s := ndpQuestions{
		sent: map[netip.Addr]ndpQuestion{}, stored: map[ndpEntry]bool{},
		devices: map[string]bool{}, turnEnds: map[netip.Addr][]string{}, before: map[netip.Addr]bool{},
		own: ns.prefixes(iface), known: map[ndpEntry]NDPNeighbor{}, states: map[netip.Addr]string{},
		open: map[ndpEntry]bool{}, gone: map[ndpEntry]bool{}, unsaid: map[ndpEntry]bool{},
		holders: map[netip.Addr]string{},
		offered: map[ndpEntry]discovery.IPv6Address{}, asked: map[netip.Addr]bool{},
		leftOvers: &ns.leftOvers, doubtful: map[ndpEntry]bool{},
	}
	if s.err = ns.gather(ctx, iface, &s, stored); s.err != nil {
		return ndpSweep{err: s.err}
	}
	defer s.end()

	pace, poll := time.NewTicker(ns.pace), time.NewTicker(ndpPoll)
	defer pace.Stop()
	defer poll.Stop()
	next := s.next(&ns.turns, &ns.deviceTurns)
	defer func() {
		ns.turns.forget(func(addr netip.Addr) bool { _, listed := s.states[addr]; return listed })
		ns.deviceTurns.forget(func(device string) bool { return s.devices[device] })
	}()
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
			if s.err = ns.look(iface, &s); s.err != nil {
				return ndpSweep{err: s.err}
			}
		case <-sending:
			addr := next[0]
			next = next[1:]
			ns.turns.took(addr)
			for _, device := range s.turnEnds[addr] {
				ns.deviceTurns.took(device)
			}
			question, err := ns.ask(iface, addr)
			if err == nil {
				s.sent[addr] = question
			}
			s.asked[addr] = err == nil
			s.before[addr] = s.states[addr] == neighFailed
			settled = time.Now().Add(ndpSettleMax)
		}
	}
	s.done = true
	return s.result(s.sameLink(ns.prefixes(iface)))
}

// look reads the table.
func (ns *NDPScanner) look(iface string, s *ndpQuestions) error {
	table, err := ns.read(iface)
	if err != nil {
		return fmt.Errorf("read the IPv6 neighbours: %w", err)
	}
	s.note(table, time.Now())
	return nil
}

// gather finds the addresses to ask: those in the table, those stored, and those that
// answer the question to all, which comes first as it fills the table.
func (ns *NDPScanner) gather(
	ctx context.Context, iface string, s *ndpQuestions, stored func(context.Context) ([]discovery.IPv6Address, error),
) error {
	answered, err := ns.everybody(ctx, iface, s.own)
	if errors.Is(err, errTooManyAnswers) {
		s.unread = err
	} else if err != nil {
		logging.GetLogger().DebugContext(ctx, "Cannot ask all IPv6 devices at once", "interface", iface, "error", err)
	}
	if err = ns.look(iface, s); err != nil {
		return err
	}
	if stored != nil {
		addresses, storedErr := stored(ctx)
		if storedErr != nil {
			return fmt.Errorf("read the stored IPv6 addresses: %w", storedErr)
		}
		s.add(addresses)
	}
	s.addAnswered(answered)
	return nil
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
	gone   map[ndpEntry]bool        // false where another device has the address
	unsaid map[ndpEntry]bool        // the system gave up, but maybe not on this device
	// holders are the devices at which the table listed an address, "" if there were
	// several or it did not tell.
	holders map[netip.Addr]string
	// answered are the addresses that answered the question to all.
	answered []netip.Addr
	states   map[netip.Addr]string // as listed last
	asked    map[netip.Addr]bool   // false for one to which no datagram could be sent
	sent     map[netip.Addr]ndpQuestion
	stored   map[ndpEntry]bool // those that only Seed remembered
	// devices are the MAC addresses of all that have an IPv6 address.
	devices map[string]bool
	// turnEnds has the devices whose turn is over once an address was asked.
	turnEnds map[netip.Addr][]string
	// offered are the addresses that Seed remembers, as it does.
	offered map[ndpEntry]discovery.IPv6Address
	// before are the addresses on which the system had given up before it was asked, and
	// that it did not list otherwise since.
	before map[netip.Addr]bool
	// leftOvers are those that the system may call REACHABLE from the network before. The
	// sweep came across the doubtful ones, and nothing confirmed them yet.
	leftOvers *leftOvers[ndpEntry]
	doubtful  map[ndpEntry]bool

	done   bool  // the sweep had time for everybody whose turn it was
	unread error // set if more devices answered the question to all than were read
	err    error
}

// add takes in the addresses that Seed remembers and the system does not list.
func (s *ndpQuestions) add(stored []discovery.IPv6Address) {
	for _, a := range stored {
		addr, err := netip.ParseAddr(a.Address)
		e := ndpEntry{addr, normalizeMac(a.MAC)}
		if err == nil && e.mac != "" {
			s.devices[e.mac], s.offered[e] = true, a
			s.remember(e)
		}
	}
}

// addAnswered takes in the addresses that answered the question to all. Where Seed
// remembers the device at one, only that device counts as not asked if its turn does not
// come, so that in a network with more devices than a sweep asks the others can count.
func (s *ndpQuestions) addAnswered(answered []netip.Addr) {
	s.answered = answered
	remembered := map[netip.Addr]bool{}
	for e := range s.open {
		remembered[e.addr] = true
	}
	for _, addr := range answered {
		if !remembered[addr] {
			s.remember(ndpEntry{addr: addr})
		}
	}
}

// remember has an address asked, unless the system lists it at this device or knows who
// has it now. An answer to the question to all does not tell the MAC address: the system
// does once it has asked.
func (s *ndpQuestions) remember(e ndpEntry) {
	if _, listed := s.known[e]; listed || s.mine(e.addr) {
		return
	}
	if state := s.states[e.addr]; state == neighReachable || state == neighPermanent {
		if e.mac != "" {
			s.gone[e] = false
		}
		return
	}
	s.open[e], s.stored[e] = true, true
	if _, listed := s.states[e.addr]; !listed {
		s.states[e.addr] = ""
	}
}

func (s *ndpQuestions) mine(addr netip.Addr) bool {
	return slices.ContainsFunc(s.own, func(p netip.Prefix) bool { return p.Addr() == addr })
}

func (s *ndpQuestions) end() {
	for _, question := range s.sent {
		question.end()
	}
}

// note takes in the table as read at now.
func (s *ndpQuestions) note(table []NDPNeighbor, now time.Time) {
	listed, states := make(map[ndpEntry]bool, len(table)), make(map[netip.Addr]string, len(table))
	reachable := make(map[ndpEntry]bool)
	for _, n := range table {
		addr, err := netip.ParseAddr(n.IPv6)
		if err != nil {
			continue
		}
		n.MAC = normalizeMac(n.MAC)
		if n.State == neighReachable {
			e := ndpEntry{addr, n.MAC}
			reachable[e] = true
			if s.doubtful[e] = s.leftOvers.has(e); s.doubtful[e] {
				n.State = neighStale // it says as much
			}
		}
		states[addr] = n.State
		if n.MAC == "" && s.claimed(addr, n.State) {
			s.holders[addr] = ""
		}
		if s.mine(addr) || addr.IsMulticast() || n.MAC == "" || !mayBeThere(n.State) {
			continue
		}
		e := ndpEntry{addr, n.MAC}
		listed[e] = true
		s.devices[e.mac] = true
		delete(s.gone, e)
		delete(s.unsaid, e)
		s.holdAt(e)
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
	s.leftOvers.keep(reachable)
	maps.DeleteFunc(s.before, func(addr netip.Addr, _ bool) bool { return states[addr] != neighFailed })
	s.decide(listed, states)
	maps.Copy(s.states, states)
}

// claimed reports whether an entry without a MAC address shows that somebody claimed the
// address, with one of zeros. Windows also has PROBE where it found nobody yet, so after
// our question that says nothing.
func (s *ndpQuestions) claimed(addr netip.Addr, state string) bool {
	_, asked := s.asked[addr]
	return state == neighStale || state == neighDelay || state == neighProbe && !asked
}

// holdAt notes at which device the table lists an address.
func (s *ndpQuestions) holdAt(e ndpEntry) {
	if holder, held := s.holders[e.addr]; held && holder != e.mac {
		s.holders[e.addr] = ""
	} else {
		s.holders[e.addr] = e.mac
	}
}

// decide closes the questions that the table answers.
func (s *ndpQuestions) decide(listed map[ndpEntry]bool, states map[netip.Addr]string) {
	for e := range s.open {
		if listed[e] {
			continue
		}
		taken := states[e.addr] == neighReachable
		if s.asked[e.addr] && s.gaveUp(e.addr, states) || s.stored[e] && taken {
			delete(s.open, e)
			delete(s.known, e)
			if !taken && s.disputed(e) {
				s.unsaid[e] = true
			} else {
				s.gone[e] = !taken
			}
		}
	}
}

// disputed reports whether somebody may be at an address on which the system gave up. It
// asks an address that it listed at another device only there. Whoever answered the
// question to all was here a moment ago.
func (s *ndpQuestions) disputed(e ndpEntry) bool {
	holder, held := s.holders[e.addr]
	return held && holder != e.mac || slices.Contains(s.answered, e.addr)
}

// gaveUp reports whether the system asked an address and got no answer. An entry can also
// be missing because somebody emptied the table, or the link went down; the system was
// not asking then. Windows lists an address on which it gave up, and calls it PROBE from
// the question on, so there a missing entry says nothing.
func (s *ndpQuestions) gaveUp(addr netip.Addr, states map[netip.Addr]string) bool {
	if question, sent := s.sent[addr]; sent && question.gaveUp() {
		return true
	}
	if state, listed := states[addr]; listed {
		return state == neighFailed && !s.before[addr]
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

// next is whom to ask: the devices asked longest ago first, each at all its addresses, as
// its silence says nothing before all of them were asked. The addresses alone do not tell
// whose turn it is, as Seed offers other ones of a device each time. The ranges of our own addresses do
// not tell who is on the link, as an address from DHCPv6 has a range of its own. For one
// that is not, the system asks the gateway instead, and its entry stays as it is.
func (s *ndpQuestions) next(turns *turns[netip.Addr], deviceTurns *turns[string]) []netip.Addr {
	devices := map[string][]netip.Addr{}
	for e := range s.open {
		device := cmp.Or(e.mac, e.addr.String())
		devices[device] = append(devices[device], e.addr)
	}
	for _, addrs := range devices {
		slices.SortFunc(addrs, turns.longestAgo)
	}
	order := slices.SortedFunc(maps.Keys(devices), func(a, b string) int {
		return cmp.Or(deviceTurns.longestAgo(a, b), turns.longestAgo(devices[a][0], devices[b][0]))
	})
	var next []netip.Addr
	for _, mac := range order {
		// One that is cut off goes on next time, unless it has more than a sweep can ask.
		last := devices[mac][min(len(devices[mac]), ndpAskMax)-1]
		s.turnEnds[last] = append(s.turnEnds[last], mac)
		for _, addr := range devices[mac] {
			if len(next) < ndpAskMax && !slices.Contains(next, addr) {
				next = append(next, addr)
			}
		}
	}
	return next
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
	notAsked, err := s.notAsked()
	out := ndpSweep{neighbors: slices.Collect(maps.Values(s.known)), err: err}
	heard, anybody := map[string]bool{}, false
	for _, n := range out.neighbors {
		if !n.LastSeen.IsZero() {
			heard[n.MAC] = true
			anybody = anybody || n.State != neighPermanent
		}
	}
	// Where nobody at all was heard, the reason may be this computer: macOS hides its
	// table from some programs, and can refuse to send for them.
	linkLocalGone := map[string]bool{}
	for e, gaveUp := range s.gone {
		if others, seen := linkLocalGone[e.mac]; e.addr.IsLinkLocalUnicast() {
			linkLocalGone[e.mac] = gaveUp && (others || !seen)
		}
	}
	for mac := range s.devices {
		switch {
		case heard[mac]:
		case !sameLink || !anybody || notAsked[mac]:
			out.notAsked = append(out.notAsked, mac)
		case linkLocalGone[mac]:
			out.linkLocalGone = append(out.linkLocalGone, mac)
		}
	}
	for e, address := range s.offered {
		if _, tried := s.asked[e.addr]; (tried || !s.open[e]) && !s.unsaid[e] {
			out.asked = append(out.asked, address)
		}
	}
	return out
}

// notAsked are the devices with an address that was not asked, or not long enough, or where
// the system may have asked another device. The error is set if somebody was not asked who
// it is.
func (s *ndpQuestions) notAsked() (map[string]bool, error) {
	devices, err := map[string]bool{}, s.unread
	for e := range s.unsaid {
		devices[e.mac] = true
	}
	for e := range s.open {
		if e.mac == "" {
			err = errNotAllKnown
		}
		_, tried := s.asked[e.addr]
		if !s.done || !tried || s.doubtful[e] || e.addr.IsLinkLocalUnicast() || s.inOurRanges(e.addr) {
			devices[e.mac] = true
		}
	}
	return devices, err
}

func (s *ndpQuestions) inOurRanges(addr netip.Addr) bool {
	return slices.ContainsFunc(s.own, func(p netip.Prefix) bool { return p.Contains(addr) })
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
func sendEmpty(iface string, addr netip.Addr, port uint16) (*net.UDPConn, error) {
	if addr.IsLinkLocalUnicast() {
		addr = addr.WithZone(iface)
	}
	dialer := net.Dialer{Control: egress.Control(iface)}
	conn, err := dialer.DialUDP(context.Background(), "udp6", netip.AddrPort{}, netip.AddrPortFrom(addr, port))
	if err != nil {
		return nil, err
	}
	if err = ipv6.NewConn(conn).SetHopLimit(1); err == nil {
		_, err = conn.Write(nil)
	}
	if err != nil {
		return nil, errors.Join(err, conn.Close())
	}
	return conn, nil
}
