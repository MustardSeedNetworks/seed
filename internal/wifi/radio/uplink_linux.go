//go:build linux

package radio

import (
	"errors"
	"fmt"
	"net"
	"net/netip"

	"github.com/vishvananda/netlink"
)

// Supported reports whether Seed can take a Wi-Fi card on this system.
const Supported = true

type hostRoutes struct{}

func (hostRoutes) Defaults() ([]defaultRoute, error) {
	var found []defaultRoute
	for _, family := range []int{netlink.FAMILY_V4, netlink.FAMILY_V6} {
		all, err := netlink.RouteList(nil, family)
		if err != nil {
			return nil, fmt.Errorf("read the routes: %w", err)
		}
		for _, r := range all {
			if r.Dst != nil {
				if ones, _ := r.Dst.Mask.Size(); ones != 0 {
					continue
				}
			}
			for _, index := range nextHops(r) {
				link, linkErr := netlink.LinkByIndex(index)
				if linkErr != nil {
					continue // gone since the routes were read
				}
				found = append(found, defaultRoute{
					iface: describe(link, netlink.LinkByIndex), ipv6: family == netlink.FAMILY_V6, metric: r.Priority,
				})
			}
		}
	}
	return found, nil
}

func nextHops(r netlink.Route) []int {
	if len(r.MultiPath) == 0 {
		return []int{r.LinkIndex}
	}
	var hops []int
	for _, hop := range r.MultiPath {
		hops = append(hops, hop.LinkIndex)
	}
	return hops
}

func (hostRoutes) Via(peer netip.Addr) (iface, error) {
	if zone := peer.Zone(); zone != "" {
		link, err := netlink.LinkByName(zone)
		if err != nil {
			return iface{}, fmt.Errorf("read %s: %w", zone, err)
		}
		return describe(link, netlink.LinkByIndex), nil
	}
	found, err := netlink.RouteGet(net.IP(peer.AsSlice()))
	if err != nil {
		return iface{}, fmt.Errorf("find the route to %s: %w", peer, err)
	}
	if len(found) == 0 {
		return iface{}, errors.New("no route")
	}
	link, err := netlink.LinkByIndex(found[0].LinkIndex)
	if err != nil {
		return iface{}, fmt.Errorf("read a route's interface: %w", err)
	}
	return describe(link, netlink.LinkByIndex), nil
}

func (hostRoutes) Holds(card string, addr netip.Addr) (bool, error) {
	link, err := netlink.LinkByName(card)
	if err != nil {
		return false, fmt.Errorf("read %s: %w", card, err)
	}
	addrs, err := netlink.AddrList(link, netlink.FAMILY_ALL)
	if err != nil {
		return false, fmt.Errorf("read the addresses of %s: %w", card, err)
	}
	for _, a := range addrs {
		if held, ok := netip.AddrFromSlice(a.IP); ok && held.Unmap() == addr.WithZone("") {
			return true, nil
		}
	}
	return false, nil
}

func describe(link netlink.Link, byIndex func(int) (netlink.Link, error)) iface {
	attrs := link.Attrs()
	found := iface{
		name: attrs.Name,
		// A driver that does not report its state is taken to be up.
		up: attrs.OperState == netlink.OperUp || attrs.OperState == netlink.OperUnknown,
	}
	switch link.Type() {
	case "device":
		found.real = attrs.Flags&net.FlagLoopback == 0
	case "bond":
		found.real = true
	case "vlan":
		// The parent of a VLAN that was moved into a container has its index in
		// another namespace, where the same number is another interface.
		if attrs.NetNsID >= 0 {
			found.real = true
			break
		}
		if parent, err := byIndex(attrs.ParentIndex); err == nil {
			under := describe(parent, byIndex)
			under.up = under.up && found.up
			return under
		}
	case "bridge":
		found.bridge = true
	}
	return found
}
