//go:build darwin

package enumerate

import (
	"cmp"
	"fmt"
	"net"
	"net/netip"
	"syscall"
	"time"

	"golang.org/x/net/route"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// ribTypeFlags is NET_RT_FLAGS (2), the sysctl that returns routes carrying a
// given flag. golang.org/x/net/route exports RIBTypeRoute (1) and
// RIBTypeInterface (3) but not this one, and neither holds the neighbour
// cache.
const ribTypeFlags route.RIBType = 2

// ribTypeDumpXFlags is NET_RT_DUMPX_FLAGS (9): the same routes with the times until
// which a neighbour counts as heard, which RIB type 2 does not carry.
const ribTypeDumpXFlags route.RIBType = 9

// readARPTablePlatform reads the IPv4 neighbour cache on macOS from the
// routing socket, the same source `arp -an` reads.
//
// Both halves of the call matter (#2272). The family must be AF_INET, and the
// flag argument must be RTF_LLINFO: NET_RT_FLAGS filters on the flag it is
// given, so asking for 0 asks for routes with no flags and the kernel returns
// zero bytes — which is why this reported an empty table while `arp -an`
// listed nine neighbours. Measured on Darwin 27.0.0, 2026-09-03:
//
//	AF_INET NET_RT_FLAGS arg=0            bytes=0
//	AF_INET NET_RT_FLAGS arg=RTF_LLINFO   bytes=1292  9 entries, byte-identical to `arp -an`
//
// Parsing is route.ParseRIB's rather than hand-walked byte offsets. The offsets
// this replaces mis-read every sockaddr_dl as 02:00:00:00:00:00 and left the
// IPv6 scope id embedded in the address.
func readARPTablePlatform() ([]*ARPEntry, error) {
	rib, err := route.FetchRIB(syscall.AF_INET, ribTypeFlags, syscall.RTF_LLINFO)
	if err != nil {
		return nil, fmt.Errorf("fetch routing table: %w", err)
	}

	msgs, err := route.ParseRIB(ribTypeFlags, rib)
	if err != nil {
		return nil, fmt.Errorf("parse routing table: %w", err)
	}

	inbound, err := readInboundTimes()
	if err != nil {
		logging.GetLogger().Debug("Cannot read when the neighbours were heard", "error", err)
	}
	now := time.Now()

	// Everything the kernel holds; the caller filters. See arp_linux.go.
	entries := make([]*ARPEntry, 0, len(msgs))
	for _, msg := range msgs {
		rm, ok := msg.(*route.RouteMessage)
		if !ok {
			continue
		}
		if entry := arpEntryFromRoute(rm); entry != nil {
			entry.State = inboundState(inbound, entry.IP, rm.Index, now)
			entries = append(entries, entry)
		}
	}

	return entries, nil
}

// readInboundTimes asks for the times. The call is not in the public headers, so a
// later macOS may answer differently; that is an error, and no entry counts.
func readInboundTimes() (map[neighbourKey]time.Time, error) {
	rib, err := route.FetchRIB(syscall.AF_INET, ribTypeDumpXFlags, syscall.RTF_LLINFO)
	if err != nil {
		return nil, fmt.Errorf("fetch neighbour times: %w", err)
	}
	return inboundTimes(rib)
}

// inboundState puts the time of an entry in the words of Linux. Our own address and
// an entry set by hand have none.
func inboundState(inbound map[neighbourKey]time.Time, ip string, index int, now time.Time) string {
	addr, err := netip.ParseAddr(ip)
	until, known := inbound[neighbourKey{addr, index}]
	switch {
	case err != nil || !known:
		return neighUnknown
	case until.IsZero():
		return neighPermanent
	case until.After(now):
		return neighReachable
	default:
		return neighStale
	}
}

// arpEntryFromRoute turns one link-layer route into an ARP entry, or nil when
// the route is not one.
//
// Skips the same rows the Linux reader skips, for the same reasons: an entry
// with no resolved link address is an unanswered probe rather than a
// neighbour, and a multicast group is not a host. macOS carries both in this
// table; netlink does not hand them to arp_linux.go.
func arpEntryFromRoute(rm *route.RouteMessage) *ARPEntry {
	if len(rm.Addrs) <= syscall.RTAX_GATEWAY {
		return nil
	}

	dst, ok := rm.Addrs[syscall.RTAX_DST].(*route.Inet4Addr)
	if !ok {
		return nil
	}
	ip := net.IP(dst.IP[:])
	if ip.IsMulticast() || ip.IsUnspecified() {
		return nil
	}

	// macOctets is defined alongside the NDP reader; both platforms' link-layer
	// addresses are Ethernet.
	link, ok := rm.Addrs[syscall.RTAX_GATEWAY].(*route.LinkAddr)
	if !ok || len(link.Addr) != macOctets {
		return nil
	}

	iface := link.Name
	if iface == "" {
		// The route to our own address goes over lo0; its link address does not.
		if byIndex, err := net.InterfaceByIndex(cmp.Or(link.Index, rm.Index)); err == nil {
			iface = byIndex.Name
		}
	}

	return &ARPEntry{
		IP:        ip.String(),
		MAC:       normalizeMac(net.HardwareAddr(link.Addr).String()),
		Interface: iface,
	}
}
