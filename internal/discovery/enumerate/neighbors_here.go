package enumerate

import (
	"net/netip"
	"slices"
	"sync"
	"time"
)

// neighborsHere are the addresses named in the frames of neighbors that were heard since
// the link came up, as far as they may be asked. swept are the ranges that are swept. Must
// be called with mu held.
func (d *DeviceDiscovery) neighborsHere(swept []netip.Prefix) []string {
	var here []string
	for _, neighbor := range d.protoManager.GetNeighbors() {
		if !neighbor.LastSeen.Before(d.addressesSince) && !neighbor.LastSeen.Before(d.linkUp) &&
			mayBeHere(neighbor.ManagementAddress, swept) {
			here = append(here, neighbor.ManagementAddress)
		}
	}
	return here
}

// hearNeighbors lets the neighbors be asked as soon as their frames arrive, if nobody
// sweeps. Otherwise the end of a sweep tells who is there.
func (d *DeviceDiscovery) hearNeighbors() {
	d.hearMu.Lock()
	defer d.hearMu.Unlock()
	for done := false; !done; {
		done = d.tryHearNeighbors()
	}
}

// tryHearNeighbors reads the ranges, which asks the system, without holding mu. It reports
// false if the network may have changed meanwhile.
func (d *DeviceDiscovery) tryHearNeighbors() bool {
	d.mu.RLock()
	passiveOnly, network := d.passiveOnly, d.networkChange
	d.mu.RUnlock()
	if !passiveOnly {
		return true
	}
	ranges := d.arpScanner.ownRanges()

	d.mu.Lock()
	defer d.mu.Unlock()
	if d.networkChange != network {
		return false
	}
	if !d.passiveOnly || d.linkDown() || d.profiler == nil {
		return true
	}
	present := make(map[string]bool)
	for _, address := range d.neighborsHere(ranges) {
		present[address] = true
	}
	d.profiler.SetPresent(present)
	return true
}

// hearInterval is how often frames lead to hearNeighbors at most. Anybody on the link can
// send many.
const hearInterval = time.Second

// heardSoon is when hearNeighbors runs next for a frame.
type heardSoon struct {
	mu   sync.Mutex
	due  bool // It will, and sees every frame until then
	next time.Time
}

// hearNeighborsSoon is hearNeighbors for a frame: at once, or when hearInterval has passed
// since the last one.
func (d *DeviceDiscovery) hearNeighborsSoon() {
	d.heard.mu.Lock()
	defer d.heard.mu.Unlock()
	if d.heard.due {
		return
	}
	d.heard.due = true
	time.AfterFunc(time.Until(d.heard.next), func() {
		d.heard.mu.Lock()
		d.heard.due, d.heard.next = false, time.Now().Add(hearInterval)
		d.heard.mu.Unlock()
		d.hearNeighbors()
	})
}

// mayBeHere reports whether an address that a frame names may be asked. Anybody on the link
// can send any address, so it counts only in a range that is swept anyway. An IPv6
// link-local one leads nowhere else than to this link; today no IPv6 address is asked.
func mayBeHere(address string, swept []netip.Prefix) bool {
	addr, err := netip.ParseAddr(address)
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	if addr.IsLinkLocalUnicast() && addr.Is6() {
		return true
	}
	here := false
	for _, prefix := range swept {
		if prefix.Contains(addr) {
			if !oneDevice(prefix, addr) {
				return false
			}
			here = true
		}
	}
	return here && (addr.IsGlobalUnicast() || addr.IsLinkLocalUnicast())
}

// oneDevice reports whether addr, of an IPv4 range, is neither the range's own address nor
// the one that reaches every device in it.
func oneDevice(prefix netip.Prefix, addr netip.Addr) bool {
	if cidrBits32-prefix.Bits() < subnetExcludeCount { // a /31 or /32 has neither
		return true
	}
	return addr != prefix.Masked().Addr() && prefix.Contains(addr.Next())
}

// outsideScan returns whether an IPv4 address is in none of the networks that are scanned.
// It says no if the interface has none now, as nothing can be told then.
func (s *ARPScanner) outsideScan() func(address string) bool {
	if _, _, err := s.ownSubnet(); err != nil {
		return func(string) bool { return false }
	}
	scanned := s.ownRanges()
	return func(address string) bool {
		addr, err := netip.ParseAddr(address)
		return err == nil && addr.Is4() &&
			!slices.ContainsFunc(scanned, func(network netip.Prefix) bool { return network.Contains(addr) })
	}
}

// ownRanges are the range that the interface has now and the target networks.
func (s *ARPScanner) ownRanges() []netip.Prefix {
	var ranges []netip.Prefix
	if subnet, _, err := s.ownSubnet(); err == nil {
		if prefix, ok := ipv4Prefix(subnet); ok {
			ranges = append(ranges, prefix)
		}
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, target := range s.targetNetworks {
		if prefix, ok := ipv4Prefix(target); ok {
			ranges = append(ranges, prefix)
		}
	}
	return ranges
}
