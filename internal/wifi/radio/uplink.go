package radio

import (
	"net/netip"
	"slices"

	wificapture "github.com/MustardSeedNetworks/seed/internal/wifi/capture"
)

// Path is the way a request reached this host, seen from one Wi-Fi card.
type Path int

const (
	// PathUnknown means a program on this host passed it on, or it came through a
	// tunnel or a bridge, so its real way in is hidden.
	PathUnknown Path = iota
	// PathCard means it came over the card.
	PathCard
	// PathElsewhere means it came over another interface.
	PathElsewhere
)

// iface is the part of a network interface that says whether a cable or a
// radio is behind it.
type iface struct {
	// name is the card itself for a VLAN on one.
	name string
	// real is a network card, or a VLAN or a bond on cards. A tunnel is not:
	// it may itself run over the Wi-Fi card.
	real   bool
	bridge bool
	up     bool
}

// defaultRoute is one way out of the host.
type defaultRoute struct {
	iface  iface
	ipv6   bool
	metric int
}

// defaults lists the ways out of the host.
type defaults interface {
	Defaults() ([]defaultRoute, error)
}

// routes is what the host's routing table answers.
type routes interface {
	defaults
	// Via is the interface that carries traffic to peer.
	Via(peer netip.Addr) (iface, error)
	// Holds reports whether card has the address.
	Holds(card string, addr netip.Addr) (bool, error)
}

// Uplink reports how the host reaches its network, as far as card matters.
func Uplink(card string) (wificapture.Uplink, error) { return uplink(hostRoutes{}, card) }

// RequestPath reports whether a connection from peer to local runs over card.
func RequestPath(card string, local, peer netip.Addr) Path {
	return requestPath(hostRoutes{}, card, local, peer)
}

func uplink(host routes, card string) (wificapture.Uplink, error) {
	all, err := host.Defaults()
	if err != nil {
		return wificapture.UplinkNone, err
	}
	// Tunnels are left out: what carries one is among the rest.
	all = slices.DeleteFunc(all, func(r defaultRoute) bool {
		return !r.iface.up || !r.iface.real && !r.iface.bridge
	})
	if len(all) == 0 {
		return wificapture.UplinkNone, nil
	}
	for _, ipv6 := range []bool{false, true} {
		best := -1
		for i, r := range all {
			if r.ipv6 == ipv6 && (best < 0 || r.metric < all[best].metric) {
				best = i
			}
		}
		if best >= 0 && all[best].iface.name == card {
			return wificapture.UplinkCard, nil
		}
	}
	return wificapture.UplinkElsewhere, nil
}

// OtherWayOut reports whether the host has a default route that does not use
// card.
func OtherWayOut(card string) bool { return otherWayOut(hostRoutes{}, card) }

func otherWayOut(host defaults, card string) bool {
	all, err := host.Defaults()
	return err == nil && leavesWithout(all, card)
}

func leavesWithout(all []defaultRoute, card string) bool {
	return slices.ContainsFunc(all, func(r defaultRoute) bool {
		return r.iface.up && (r.iface.real || r.iface.bridge) && r.iface.name != card
	})
}

// WaysOut reports in which versions of IP the host has a default route that does
// not use card.
func WaysOut(card string) (wificapture.WaysOut, error) { return waysOut(hostRoutes{}, card) }

func waysOut(host defaults, card string) (wificapture.WaysOut, error) {
	all, err := host.Defaults()
	if err != nil {
		return wificapture.WaysOut{}, err
	}
	return wificapture.WaysOut{
		IPv4: leavesWithout(version(all, false), card), IPv6: leavesWithout(version(all, true), card),
	}, nil
}

// version is the routes of one version of IP.
func version(all []defaultRoute, ipv6 bool) []defaultRoute {
	return slices.DeleteFunc(slices.Clone(all), func(r defaultRoute) bool { return r.ipv6 != ipv6 })
}

// onlyWayOut reports whether the host has a default route over card and none
// without it, in IPv4 or in IPv6: a way out in one does not serve the other.
func onlyWayOut(host defaults, card string) (bool, error) {
	all, err := host.Defaults()
	if err != nil {
		return false, err
	}
	for _, ipv6 := range []bool{false, true} {
		same := version(all, ipv6)
		over := slices.ContainsFunc(same, func(r defaultRoute) bool { return r.iface.name == card })
		if over && !leavesWithout(same, card) {
			return true, nil
		}
	}
	return false, nil
}

func requestPath(host routes, card string, local, peer netip.Addr) Path {
	local, peer = local.Unmap(), peer.Unmap()
	if onCard, err := host.Holds(card, local); err != nil {
		return PathUnknown
	} else if onCard {
		return PathCard
	}
	if peer.IsLoopback() || peer.WithZone("") == local.WithZone("") {
		return PathUnknown
	}
	via, err := host.Via(peer)
	switch {
	case err != nil:
		return PathUnknown
	case via.name == card:
		return PathCard
	case !via.real:
		return PathUnknown
	}
	return PathElsewhere
}
