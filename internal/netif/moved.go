package netif

import (
	"net"
	"net/netip"
	"slices"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

const (
	// clockMargin is more than a clock is corrected by between two ticks.
	clockMargin = 2 * time.Second
	// lateTick is longer than a busy computer delays a tick.
	lateTick = 10 * time.Second
	// ipv6NetworkBits is the length of the prefix that an IPv6 network has.
	ipv6NetworkBits = 64
)

// sighting is what a tick saw of the interface.
type sighting struct {
	at       time.Time
	prefixes []netip.Prefix
}

// movedSince reports whether the computer may have come to another network between before
// and s: it slept, or the interface has other networks. The first sighting has none before.
func (s sighting) movedSince(before sighting) bool {
	if before.at.IsZero() {
		return false
	}
	wall := s.at.Round(0).Sub(before.at.Round(0))
	return slept(wall, s.at.Sub(before.at)) || !slices.Equal(s.prefixes, before.prefixes)
}

// slept reports whether the computer slept between two ticks, which are wall apart by the
// clock on the wall and ticked by the one that times are measured with. That one stands
// still during sleep on Linux and macOS, and goes on on Windows.
func slept(wall, ticked time.Duration) bool {
	return wall-ticked > clockMargin || ticked > lateTick
}

// networksOf are the networks of addrs. The addresses themselves do not count, as a
// computer changes its IPv6 ones daily.
func networksOf(addrs []net.Addr) []netip.Prefix {
	var prefixes []netip.Prefix
	for _, addr := range addrs {
		prefix, err := netip.ParsePrefix(addr.String())
		if err != nil || prefix.Addr().IsLinkLocalUnicast() {
			continue // the same on every network
		}
		bits := prefix.Bits()
		if prefix.Addr().Is6() {
			bits = ipv6NetworkBits
		}
		prefixes = append(prefixes, netip.PrefixFrom(prefix.Addr(), bits).Masked())
	}
	slices.SortFunc(prefixes, netip.Prefix.Compare)
	return slices.Compact(prefixes)
}

// look reads the state of the link, and reports whether the computer may have moved since
// the last tick.
func (m *LinkMonitor) look() (LinkState, bool) {
	m.mu.RLock()
	name := m.interfaceName
	m.mu.RUnlock()
	state, prefixes, err := m.read(name)
	m.noteUnreadable(name, err)
	now := sighting{at: time.Now(), prefixes: prefixes}

	m.mu.Lock()
	defer m.mu.Unlock()
	if name != m.interfaceName {
		return LinkStateUnknown, false // it was asked about the one before
	}
	before := m.seen
	if err != nil {
		now.prefixes = before.prefixes
	}
	m.seen = now
	return state, now.movedSince(before)
}

// notifyMoved reports that the interface may lead to another network, unless its link is
// down.
func (m *LinkMonitor) notifyMoved() {
	m.mu.Lock()
	if m.lastState == LinkStateDown {
		m.mu.Unlock()
		return
	}
	m.changes++
	event := LinkEvent{Interface: m.interfaceName, State: LinkStateUp, Timestamp: time.Now(), Change: m.changes}
	callbacks := slices.Clone(m.moved)
	m.mu.Unlock()
	logging.GetLogger().Info("The interface may lead to another network", "interface", event.Interface)
	m.notifyCallbacks(event, callbacks)
}
