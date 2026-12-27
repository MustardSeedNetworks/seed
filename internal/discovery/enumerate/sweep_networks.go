package enumerate

import (
	"net"
	"net/netip"
	"slices"
	"strings"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
)

// sharedGatewayMACs are the beginnings of the addresses that redundant routers share.
// They are the same at every site, so they do not tell two sites apart.
func sharedGatewayMACs() []string {
	return []string{
		"00:00:5E:00:01:", "00:00:5E:00:02:", // VRRP
		"00:00:0C:07:AC:", "00:00:0C:9F:F", "00:05:73:A0:", // HSRP
		"00:07:B4:00:", // GLBP
	}
}

// sweepNetworks tells in which network an address of the last sweep is, and which
// networks the sweep covered.
type sweepNetworks struct {
	own        netip.Prefix   // the range of the interface; not valid if it has none of the network's
	scopes     []netip.Prefix // the primary subnet and the target networks
	gatewayMAC string         // "" if it does not tell the site
	covered    []discovery.DeviceNetwork
}

// networks goes through what the last sweep heard. gateway is the address of the
// default gateway of the interface that was swept, "" if it has none.
func (s *ARPScanner) networks(gateway string, own []net.IP) sweepNetworks {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var n sweepNetworks
	primary, hasPrimary := ipv4Prefix(s.subnet)
	if hasPrimary {
		n.scopes = append(n.scopes, primary)
		if !primary.Addr().IsLinkLocalUnicast() {
			n.own = primary
		}
	}
	for _, target := range s.targetNetworks {
		if prefix, ok := ipv4Prefix(target); ok {
			n.scopes = append(n.scopes, prefix)
		}
	}
	// An entry left over from another site may have the address of this gateway.
	if entry := s.entries[gateway]; entry != nil && s.heardAt(gateway, entry) && !sharedGateway(entry.MAC) {
		n.gatewayMAC = entry.MAC
	}
	if n.gatewayMAC == "" {
		return n
	}

	others := s.othersHeard(n, own)
	for _, block := range s.whole {
		// A device on this link that ignores ping is known only from the ARP table.
		blind := hasPrimary && primary.Overlaps(block) && s.neighbourProblem != ""
		if network := (discovery.DeviceNetwork{Prefix: block.String(), GatewayMAC: n.gatewayMAC}); others[block] &&
			!blind && !slices.Contains(n.covered, network) {
			n.covered = append(n.covered, network)
		}
	}
	return n
}

// heardAt reports whether somebody was heard at ip. Nobody has to be there for an entry
// that was set by hand. Must be called with mu held.
func (s *ARPScanner) heardAt(ip string, entry *ARPEntry) bool {
	return !entry.LastSeen.IsZero() && (entry.State != neighPermanent || s.swept[ip])
}

// wasHeard is heardAt for an entry of the last sweep, for a caller that does not hold mu.
func (s *ARPScanner) wasHeard(entry *ARPEntry) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.heardAt(entry.IP, entry)
}

// othersHeard has the ranges in which a device was heard that is neither the gateway,
// at any of its addresses, nor this computer. Must be called with mu held.
func (s *ARPScanner) othersHeard(n sweepNetworks, own []net.IP) map[netip.Prefix]bool {
	others := make(map[netip.Prefix]bool)
	for ip, entry := range s.entries {
		addr, err := netip.ParseAddr(ip)
		mine := slices.ContainsFunc(own, func(addr net.IP) bool { return addr.String() == ip })
		if err == nil && s.heardAt(ip, entry) && entry.MAC != n.gatewayMAC && !mine {
			others[n.prefix(addr)] = true
		}
	}
	return others
}

func sharedGateway(mac string) bool {
	return mac == "" || slices.ContainsFunc(sharedGatewayMACs(), func(start string) bool {
		return strings.HasPrefix(mac, start)
	})
}

// place is what tells the network of the interface from another.
type place struct {
	prefix     netip.Prefix // not valid if it is not known
	gatewayMAC string       // "" if it is not known, or does not tell the site
}

// another reports whether now is certainly another network than p. A network with two
// names (SSIDs) is one, and one name is used at many sites, so the name does not count.
func (p place) another(now place) bool {
	if !p.prefix.IsValid() || !now.prefix.IsValid() {
		return false
	}
	return now.prefix != p.prefix ||
		p.gatewayMAC != "" && now.gatewayMAC != "" && now.gatewayMAC != p.gatewayMAC
}

// with is p after now, the same network, was heard. What now does not say stays.
func (p place) with(now place) place {
	if !now.prefix.IsValid() {
		return p
	}
	if now.gatewayMAC == "" && now.prefix == p.prefix {
		now.gatewayMAC = p.gatewayMAC
	}
	return now
}

// prefix is the range that is swept together with addr: the smallest network it is
// in, or its /24 if that is wider.
func (n sweepNetworks) prefix(addr netip.Addr) netip.Prefix {
	bits := cidrMask24
	for _, scope := range n.scopes {
		if scope.Contains(addr) {
			bits = max(bits, scope.Bits())
		}
	}
	return netip.PrefixFrom(addr, bits).Masked()
}

// of is the network of a device heard at ip, the zero value if it is not known.
func (n sweepNetworks) of(ip string) discovery.DeviceNetwork {
	addr, err := netip.ParseAddr(ip)
	if err != nil || !addr.Is4() || n.gatewayMAC == "" {
		return discovery.DeviceNetwork{}
	}
	return discovery.DeviceNetwork{Prefix: n.prefix(addr).String(), GatewayMAC: n.gatewayMAC}
}

// addressesNotAsked are the silent addresses that the last SNMP probe did not get to, and
// those of which the last sweep could not tell whether the device is still there.
func (s *ARPScanner) addressesNotAsked() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Concat(s.notAsked, s.doubtful)
}

// noSNMP reports whether the last sweep had no credential to ask with.
func (s *ARPScanner) noSNMP() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snmpProber == nil || s.snmpProbe.Skipped == nobodyToAskWith
}
