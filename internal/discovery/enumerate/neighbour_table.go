package enumerate

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// The states of a neighbour, in the words of Linux. Windows has the same ones;
// macOS has times instead, of which arp_darwin.go makes the first two.
const (
	neighReachable = "REACHABLE"
	neighStale     = "STALE"
	neighDelay     = "DELAY"
	neighProbe     = "PROBE"
	neighFailed    = "FAILED"
	neighPermanent = "PERMANENT"
	neighUnknown   = "UNKNOWN"
)

// A system asks a stale neighbour again after 5 s in DELAY and gives up after
// three requests, one a second. Measured on Linux and Windows: settled by 9 s.
const (
	neighbourSettleMax  = 10 * time.Second
	neighbourSettlePoll = time.Second
)

// neighbourPoll is how often the ARP table is read while a sweep runs. A device that
// answered stays REACHABLE for at least 15 s on Linux, and longer elsewhere.
const neighbourPoll = 5 * time.Second

// leftOverTime is longer than any system calls an entry REACHABLE without having heard the
// device again: up to 45 s on Linux and Windows, up to 180 s on macOS.
const leftOverTime = 3*time.Minute + 10*time.Second

// neighbour is an entry of the ARP table.
type neighbour struct{ ip, mac string }

// leftOvers are the entries of a table that may be of the network before, as the interface
// may lead to another now and the system keeps them if the link was not lost.
type leftOvers[E comparable] struct {
	mu      sync.Mutex
	entries map[E]bool // nil is all
	until   time.Time
	doubts  int // how often doubt was called
}

// doubt takes every entry that the system calls REACHABLE for a left-over. note then tells
// which ones are.
func (l *leftOvers[E]) doubt() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.doubts++
	l.entries, l.until = nil, time.Now().Add(leftOverTime)
}

// note limits doubt to the entries that read returns, those that are there now. If it
// cannot read them, all stay in doubt.
func (l *leftOvers[E]) note(read func() (map[E]bool, error)) {
	l.mu.Lock()
	doubts := l.doubts
	l.mu.Unlock()
	entries, err := read()
	l.mu.Lock()
	defer l.mu.Unlock()
	if err == nil && l.doubts == doubts { // otherwise the network may have changed again
		l.entries = entries
	}
}

func (l *leftOvers[E]) has(entry E) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return time.Now().Before(l.until) && (l.entries == nil || l.entries[entry])
}

// keep drops all but those in still. The system has confirmed another one anew if it calls
// it REACHABLE again.
func (l *leftOvers[E]) keep(still map[E]bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	maps.DeleteFunc(l.entries, func(entry E, _ bool) bool { return !still[entry] })
}

// ends is how long until none is in doubt any more.
func (l *leftOvers[E]) ends() time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	return time.Until(l.until)
}

// noteLeftOvers notes which entries are there now. The gateway counts as one of the network
// before only with the MAC that it had in the last sweep, as the network is told by it.
func (s *ARPScanner) noteLeftOvers(gateway string) {
	s.leftOvers.note(func() (map[neighbour]bool, error) {
		entries, err := s.readARPTable()
		s.mu.RLock()
		defer s.mu.RUnlock()
		left := make(map[neighbour]bool)
		for _, entry := range entries {
			before := s.entries[entry.IP]
			isNew := entry.IP == gateway && (before == nil || before.MAC != entry.MAC)
			if entry.State == neighReachable && !isNew {
				left[neighbour{entry.IP, entry.MAC}] = true
			}
		}
		return left, err
	})
}

// leftOver reports whether entry may be of the network before.
func (s *ARPScanner) leftOver(entry *ARPEntry) bool {
	return s.leftOvers.has(neighbour{entry.IP, entry.MAC})
}

// doubtEnds is how long until the devices that the last sweep left in doubt can be told
// from those of the network before. It reports false if there are none.
func (s *ARPScanner) doubtEnds() (time.Duration, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.leftOvers.ends(), len(s.doubtful) > 0
}

// neighboursHeardDuring runs sweep and returns the entries that were REACHABLE at some
// time meanwhile. A sweep of several networks takes longer than an entry stays so.
func (s *ARPScanner) neighboursHeardDuring(sweep func()) []*ARPEntry {
	heard := make(map[neighbour]*ARPEntry)
	done := make(chan struct{})
	var reader sync.WaitGroup
	reader.Go(func() {
		tick := time.NewTicker(neighbourPoll)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
			}
			entries, err := s.readARPTable()
			if err != nil {
				continue // the read after the sweep reports it
			}
			for _, entry := range entries {
				if entry.State == neighReachable && !s.leftOver(entry) {
					entry.LastSeen = time.Now()
					heard[neighbour{entry.IP, entry.MAC}] = entry
				}
			}
		}
	})
	stop := sync.OnceFunc(func() {
		close(done)
		reader.Wait()
	})
	defer stop() // also if sweep panics
	sweep()
	stop()
	return slices.Collect(maps.Values(heard))
}

// oneForEachAddress keeps the entry that speaks for each address: the same one can
// have an entry on several interfaces, and one from before another device took it.
func oneForEachAddress(entries []*ARPEntry) []*ARPEntry {
	best := make(map[string]*ARPEntry, len(entries))
	for _, entry := range entries {
		if other := best[entry.IP]; other == nil || strongerEvidence(entry, other) > 0 {
			best[entry.IP] = entry
		}
	}
	return slices.Collect(maps.Values(best))
}

// strongerEvidence compares two entries of one address: whether the device was heard,
// how well the entry shows that it was this one, and when. The rest only makes the
// choice the same each time.
func strongerEvidence(a, b *ARPEntry) int {
	compare := func(holds func(*ARPEntry) bool) int {
		switch {
		case holds(a) == holds(b):
			return 0
		case holds(a):
			return 1
		default:
			return -1
		}
	}
	return cmp.Or(
		compare(func(e *ARPEntry) bool { return !e.LastSeen.IsZero() }),
		compare(func(e *ARPEntry) bool { return e.State == neighReachable }),
		// The system has just sent to it.
		compare(func(e *ARPEntry) bool { return e.State == neighDelay || e.State == neighProbe }),
		a.LastSeen.Compare(b.LastSeen),
		cmp.Compare(a.MAC, b.MAC), cmp.Compare(a.Interface, b.Interface),
	)
}

// settledNeighbours reads the ARP table once the system has found out whether the
// swept addresses that answered no ping are there: a device that ignores ping still
// answers ARP. The time allowed for the scan does not cut this short, a stop does.
func (s *ARPScanner) settledNeighbours(ctx context.Context) ([]*ARPEntry, error) {
	deadline := time.Now().Add(neighbourSettleMax)
	for {
		entries, err := s.readARPTable()
		if err != nil || !s.settling(entries) || !time.Now().Before(deadline) ||
			errors.Is(ctx.Err(), context.Canceled) {
			return entries, err
		}
		time.Sleep(neighbourSettlePoll)
	}
}

// settling reports whether the system is still asking for a swept address.
func (s *ARPScanner) settling(entries []*ARPEntry) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, entry := range entries {
		answered, swept := s.swept[entry.IP]
		if swept && !answered && (entry.State == neighDelay || entry.State == neighProbe) {
			return true
		}
	}
	return false
}

// markHeard sets LastSeen of the entries whose device was heard in this sweep. The
// system keeps the address of a device long after it has gone, so an entry alone
// says nothing.
func (s *ARPScanner) markHeard(entries []*ARPEntry, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, entry := range entries {
		switch {
		case s.swept[entry.IP], entry.State == neighPermanent:
			entry.LastSeen = now
		case entry.State == neighReachable && s.leftOver(entry):
			s.doubtful = append(s.doubtful, entry.IP)
		case entry.State == neighReachable:
			entry.LastSeen = now
		}
	}
}

// noteNeighbourTable records whether the ARP table can be trusted after a sweep.
// macOS gives an empty one, without an error, to a program that may not see it, so
// an address on this link that answered a ping and is not in it counts as well.
func (s *ARPScanner) noteNeighbourTable(ctx context.Context, entries []*ARPEntry, readErr error, own []net.IP) {
	problem := ""
	if readErr != nil {
		problem = readErr.Error()
	} else if ip := s.missingNeighbour(entries, own); ip != "" {
		problem = ip + " is on this link, but its entry is missing or cannot be read"
	}
	s.mu.Lock()
	previous := s.neighbourProblem
	s.neighbourProblem = problem
	s.mu.Unlock()
	if problem != "" && problem != previous {
		logging.GetLogger().WarnContext(ctx, "This computer's ARP table cannot be read, so a device that "+
			"ignores ping is not seen", "error", problem)
	}
}

// missingNeighbour finds an address of the primary subnet that the table should
// hold and does not, or holds without a state that can be read.
func (s *ARPScanner) missingNeighbour(entries []*ARPEntry, own []net.IP) string {
	listed := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if entry.State == neighUnknown && s.isInLocalSubnet(entry.IP) {
			return entry.IP
		}
		listed[entry.IP] = true
	}
	for _, ip := range own {
		listed[ip.String()] = true
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for ip, answered := range s.swept {
		if answered && !listed[ip] && s.isInLocalSubnet(ip) {
			return ip
		}
	}
	return ""
}

// NeighbourTableUnreadable reports whether the last sweep could not use this
// computer's ARP table.
func (s *ARPScanner) NeighbourTableUnreadable() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.neighbourProblem != ""
}

// ownAddresses lists the addresses of this computer. One that is in the swept
// subnet answers a ping and is not a neighbour.
func ownAddresses() []net.IP {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	own := make([]net.IP, 0, len(addrs))
	for _, addr := range addrs {
		if ipNet, ok := addr.(*net.IPNet); ok {
			own = append(own, ipNet.IP)
		}
	}
	return own
}

// resolvesNeighbours reports whether the interface has a link address, and so an
// ARP table: a tunnel has neither.
func resolvesNeighbours(name string) bool {
	iface, err := net.InterfaceByName(name)
	return err == nil && len(iface.HardwareAddr) > 0
}
