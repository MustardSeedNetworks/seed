package discovery

// problem_snmp_checks.go holds the problem checks that read what discovery's
// SNMP collector gathered from each device: an interface address whose mask
// disagrees with its network, and an SNMPv3 device that also answers a
// community string.

import (
	"fmt"
	"maps"
	"net"
	"net/netip"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/MustardSeedNetworks/seed/internal/protocols/snmp"
)

// Problem types the SNMP checks raise.
const (
	ProblemTypeBadMask       = "bad_mask"
	ProblemTypeSNMPCommunity = "snmpv3_answers_community"
)

// NetworkProblem.Metadata keys the SNMP checks set.
const (
	// MetadataReferenceSource, on a bad-mask problem, names where the
	// reference mask came from.
	MetadataReferenceSource = "referenceSource"
	// MetadataDeviceName is the name of the device the problem is on.
	MetadataDeviceName = "deviceName"
)

// maskQuorum is how many neighbouring devices must agree on a prefix before
// it stands as the network's mask when no gateway or router speaks for it.
const maskQuorum = 2

// ipv4Bits is the length of an IPv4 address in bits.
const ipv4Bits = 32

// maskedAddress is one IPv4 interface address a device reported in IP-MIB.
type maskedAddress struct {
	dev     *DiscoveredDevice
	prefix  netip.Prefix // the address with its prefix length, not masked
	ifIndex int
}

// network is the address masked to its own prefix.
func (a maskedAddress) network() netip.Prefix { return a.prefix.Masked() }

// usableIPv4 returns an IP-MIB address as a prefix the mask check can judge.
// Loopback, unspecified, link-local and multicast addresses have no network
// to agree with, a prefix of 0 means the agent did not say, and /31 and /32
// are point-to-point and host addresses whose mask is meant to differ from
// their neighbours'.
func usableIPv4(a SNMPIPAddress) (netip.Prefix, bool) {
	addr, err := netip.ParseAddr(a.Address)
	if err != nil {
		return netip.Prefix{}, false
	}
	addr = addr.Unmap()
	if !addr.Is4() || addr.IsLoopback() || addr.IsUnspecified() || addr.IsLinkLocalUnicast() || addr.IsMulticast() {
		return netip.Prefix{}, false
	}
	if a.Prefix < 1 || a.Prefix > 30 {
		return netip.Prefix{}, false
	}
	return netip.PrefixFrom(addr, a.Prefix), true
}

// maskedAddresses lists every usable IPv4 interface address of every
// SNMP-polled device, once per device and address.
func maskedAddresses(devices []*DiscoveredDevice) []maskedAddress {
	var out []maskedAddress
	for _, dev := range devices {
		if dev.SNMPData == nil {
			continue
		}
		seen := make(map[netip.Addr]bool, len(dev.SNMPData.IPAddresses))
		for _, a := range dev.SNMPData.IPAddresses {
			p, ok := usableIPv4(a)
			if !ok || seen[p.Addr()] {
				continue
			}
			seen[p.Addr()] = true
			out = append(out, maskedAddress{dev: dev, prefix: p, ifIndex: a.IfIndex})
		}
	}
	return out
}

// ownsAddress reports whether dev holds ip, as its primary address or an
// interface address.
func ownsAddress(dev *DiscoveredDevice, ip string) bool {
	if ip == "" {
		return false
	}
	if dev.IP == ip {
		return true
	}
	return dev.SNMPData != nil && slices.ContainsFunc(dev.SNMPData.IPAddresses,
		func(a SNMPIPAddress) bool { return a.Address == ip })
}

// routes reports whether dev speaks for its networks' masks: it is the seed
// host's default gateway, discovery saw it advertise itself as a router, or
// it routes to a network it is not on. Hosts report a routing table too, with
// their connected networks and often a default route, so neither makes one a
// router.
func routes(dev *DiscoveredDevice, gateway string) bool {
	if dev.IsRouter || ownsAddress(dev, gateway) {
		return true
	}
	return dev.SNMPData != nil && slices.ContainsFunc(dev.SNMPData.Routing, func(r SNMPRoute) bool {
		return r.Type == snmp.RouteTypeRemote && r.Prefix > 0
	})
}

// maskReference is the prefix length an address's network uses, and where
// that came from.
type maskReference struct {
	bits   int
	source string
	plural bool // source names more than one device
}

// maskPeers returns, for each other device with an address whose network
// contains a, that address. A device with several such addresses is one peer,
// with its most specific one, so a router with secondary addresses votes once.
func maskPeers(a maskedAddress, all []maskedAddress) []maskedAddress {
	byDevice := make(map[*DiscoveredDevice]maskedAddress)
	for _, b := range all {
		if b.dev == a.dev || !b.network().Contains(a.prefix.Addr()) {
			continue
		}
		if cur, ok := byDevice[b.dev]; !ok || b.prefix.Bits() > cur.prefix.Bits() {
			byDevice[b.dev] = b
		}
	}
	peers := slices.Collect(maps.Values(byDevice))
	slices.SortFunc(peers, func(x, y maskedAddress) int { return x.prefix.Addr().Compare(y.prefix.Addr()) })
	return peers
}

// referenceMask decides the mask a's network uses, from the peers whose
// network contains a. The gateway's own address on the network decides it
// first; failing that, routers decide it when they all agree. Otherwise the
// neighbours decide by majority: at least maskQuorum of them agreeing, and
// more than agree with a. ok is false when nothing decides.
//
// Devices that route are judged more carefully, since one of them is more
// likely to be the reference than its hosts: the gateway is never judged, a
// router is never judged by the majority, and a router is judged by other
// routers only when at least maskQuorum of them agree. Otherwise two routers
// that disagree would each be flagged against the other, though nothing says
// which is wrong.
func referenceMask(a maskedAddress, peers []maskedAddress, gateway string) (maskReference, bool) {
	if ownsAddress(a.dev, gateway) {
		return maskReference{}, false
	}
	for _, b := range peers {
		if ownsAddress(b.dev, gateway) {
			return maskReference{bits: b.prefix.Bits(), source: "the gateway " + b.prefix.Addr().String()}, true
		}
	}

	var routers []maskedAddress
	for _, b := range peers {
		if routes(b.dev, gateway) {
			routers = append(routers, b)
		}
	}
	isRouter := routes(a.dev, gateway)
	needRouters := 1
	if isRouter {
		needRouters = maskQuorum
	}
	if len(routers) >= needRouters && !slices.ContainsFunc(routers, func(b maskedAddress) bool {
		return b.prefix.Bits() != routers[0].prefix.Bits()
	}) {
		ref := maskReference{bits: routers[0].prefix.Bits(), source: "the router " + routers[0].prefix.Addr().String()}
		if len(routers) > 1 {
			ref.source, ref.plural = fmt.Sprintf("%d routers", len(routers)), true
		}
		return ref, true
	}

	if isRouter {
		return maskReference{}, false
	}
	votes := make(map[int]int, len(peers))
	for _, b := range peers {
		votes[b.prefix.Bits()]++
	}
	best, bestVotes, tied := 0, 0, false
	for _, bits := range slices.Sorted(maps.Keys(votes)) {
		switch n := votes[bits]; {
		case n > bestVotes:
			best, bestVotes, tied = bits, n, false
		case n == bestVotes:
			tied = true
		}
	}
	if tied || bestVotes < maskQuorum || bestVotes <= votes[a.prefix.Bits()] {
		return maskReference{}, false
	}
	return maskReference{
		bits:   best,
		source: fmt.Sprintf("%d of %d neighbours", bestVotes, len(peers)),
		plural: true,
	}, true
}

// detectBadMasks raises one problem per interface address whose prefix
// length differs from the one its network uses (referenceMask).
func detectBadMasks(devices []*DiscoveredDevice, gateway string, now time.Time) []NetworkProblem {
	all := maskedAddresses(devices)
	var problems []NetworkProblem
	for _, a := range all {
		ref, ok := referenceMask(a, maskPeers(a, all), gateway)
		if !ok || ref.bits == a.prefix.Bits() {
			continue
		}
		problems = append(problems, badMaskProblem(a, ref, now))
	}
	return problems
}

// BadMaskEnded reports whether devices show that ip no longer has a bad mask:
// a profiled device holds it, and its prefix length is the one its network uses.
// While nothing decides that (its peers are not profiled yet), it reports false.
func BadMaskEnded(devices []*DiscoveredDevice, gateway, ip string) bool {
	all := maskedAddresses(devices)
	ended := false
	for _, a := range all {
		if a.prefix.Addr().String() != ip {
			continue
		}
		ref, ok := referenceMask(a, maskPeers(a, all), gateway)
		if !ok || ref.bits != a.prefix.Bits() {
			return false
		}
		ended = true
	}
	return ended
}

// CommunityExposureEnded reports whether the device at ip was profiled over
// SNMP and did not answer a community beside SNMPv3.
func CommunityExposureEnded(devices []*DiscoveredDevice, ip string) bool {
	i := slices.IndexFunc(devices, func(dev *DiscoveredDevice) bool { return dev.IP == ip })
	return i >= 0 && devices[i].SNMPData != nil && !devices[i].SNMPData.AnswersCommunity
}

func badMaskProblem(a maskedAddress, ref maskReference, now time.Time) NetworkProblem {
	addr := a.prefix.Addr().String()
	verb := "uses"
	if ref.plural {
		verb = "use"
	}
	return NetworkProblem{
		ID:       uuid.New().String(),
		Category: ProblemCategoryAddressing,
		Type:     ProblemTypeBadMask,
		Severity: ProblemSeverityWarning,
		Status:   ProblemStatusActive,
		Title:    "Bad subnet mask on " + addr,
		Description: fmt.Sprintf("%s on %s has mask /%d (%s); %s %s /%d (%s) on the same network.",
			addr, deviceName(a.dev), a.prefix.Bits(), dottedMask(a.prefix.Bits()),
			ref.source, verb, ref.bits, dottedMask(ref.bits)),
		DeviceID:        a.dev.MAC,
		InterfaceName:   interfaceName(a.dev.SNMPData.Interfaces, a.ifIndex),
		IPAddress:       addr,
		CurrentValue:    float64(a.prefix.Bits()),
		ThresholdValue:  float64(ref.bits),
		Unit:            "prefix length",
		FirstSeen:       now,
		LastSeen:        now,
		OccurrenceCount: 1,
		Metadata:        map[string]any{MetadataReferenceSource: ref.source, MetadataDeviceName: deviceName(a.dev)},
	}
}

// detectCommunityExposure raises one problem per device that answered over
// SNMPv3 and also answered a configured community.
func detectCommunityExposure(devices []*DiscoveredDevice, now time.Time) []NetworkProblem {
	var problems []NetworkProblem
	for _, dev := range devices {
		if dev.SNMPData == nil || !dev.SNMPData.AnswersCommunity {
			continue
		}
		problems = append(problems, NetworkProblem{
			ID:       uuid.New().String(),
			Category: ProblemCategorySecurity,
			Type:     ProblemTypeSNMPCommunity,
			Severity: ProblemSeverityWarning,
			Status:   ProblemStatusActive,
			Title:    "SNMPv3 device answers a community string: " + deviceName(dev),
			Description: fmt.Sprintf("%s (%s) answered SNMPv3, and also answered an SNMPv2c request "+
				"made with a configured community string, which crosses the network in cleartext.",
				dev.IP, deviceName(dev)),
			DeviceID:        dev.MAC,
			IPAddress:       dev.IP,
			FirstSeen:       now,
			LastSeen:        now,
			OccurrenceCount: 1,
			Metadata:        map[string]any{MetadataDeviceName: deviceName(dev)},
		})
	}
	return problems
}

// deviceName is the name a device gives itself over SNMP, or the best name
// discovery has for it.
func deviceName(dev *DiscoveredDevice) string {
	if dev.SNMPData != nil && dev.SNMPData.System != nil && dev.SNMPData.System.SysName != "" {
		return dev.SNMPData.System.SysName
	}
	return dev.ComputeDisplayName()
}

// dottedMask renders a prefix length as a dotted-quad netmask.
func dottedMask(bits int) string {
	return net.IP(net.CIDRMask(bits, ipv4Bits)).String()
}
