//go:build linux

package netif

import (
	"fmt"
	"slices"

	"github.com/vishvananda/netlink"

	"github.com/MustardSeedNetworks/seed/internal/ifaddress"
	"github.com/MustardSeedNetworks/seed/internal/validation"
)

// netmaskToCIDR converts a dotted decimal netmask to CIDR prefix length.
func netmaskToCIDR(netmask string) (int, error) {
	prefix, ok := parseNetmask(netmask)
	if !ok {
		return 0, fmt.Errorf("invalid netmask: %s", netmask)
	}
	return prefix, nil
}

// configureStaticIPPlatform has the root helper put the address on trial.
func configureStaticIPPlatform(iface string, cfg *StaticIPConfig) error {
	request, err := fixedFrom(iface, cfg)
	if err != nil {
		return err
	}
	if used, usedErr := inUse(iface, request.Address.Addr()); usedErr != nil {
		return usedErr
	} else if used {
		return fmt.Errorf("%w: %w", ErrNotPossible, ErrAddressInUse)
	}
	return askHelper(request)
}

// configureDHCPPlatform has the helper switch the interface to DHCP, on trial
// where the system's own profile has a fixed address.
func configureDHCPPlatform(iface string) error {
	return askHelper(ifaddress.Request{Op: ifaddress.DHCP, Interface: iface})
}

// MetricForNewRoute puts a new default route after those of the other interfaces, which
// stay in use. It is nil, for the manager to go on as it does, where the
// interface has a default route or no other has one.
func MetricForNewRoute(iface string) (*int, error) {
	link, err := netlink.LinkByName(iface)
	if err != nil {
		return nil, err
	}
	all, err := defaultRoutes(nil)
	if err != nil {
		return nil, err
	}
	return metricAmong(all, link.Attrs().Index), nil
}

// MetricOfRoute is that of the interface's default route, the lowest of several,
// and nil without one.
func MetricOfRoute(iface string) (*int, error) {
	link, err := netlink.LinkByName(iface)
	if err != nil {
		return nil, err
	}
	routes, err := defaultRoutes(link)
	if err != nil || len(routes) == 0 {
		return nil, err
	}
	first := slices.MinFunc(routes, func(a, b netlink.Route) int { return a.Priority - b.Priority })
	return &first.Priority, nil
}

// MetricToKeepPlace is a metric for the interface's default route that leaves it
// before or behind those of the others, as it is now. NetworkManager numbers
// routes of one kind in the order in which they come up, which can be another
// one after a restart. It is nil without another interface that has a default
// route.
func MetricToKeepPlace(iface string) (*int, error) {
	link, err := netlink.LinkByName(iface)
	if err != nil {
		return nil, err
	}
	all, err := defaultRoutes(nil)
	if err != nil {
		return nil, err
	}
	return placeAmong(all, link.Attrs().Index), nil
}

func placeAmong(routes []netlink.Route, index int) *int {
	const (
		withoutInternet = 20000 // NetworkManager adds this while its check finds none
		room            = 2     // after a restart another one can have one more or one less
	)
	var own, others []int
	for _, route := range routes {
		metric := route.Priority
		if metric >= withoutInternet {
			metric -= withoutInternet
		}
		if route.LinkIndex == index {
			own = append(own, metric)
		} else {
			others = append(others, metric)
		}
	}
	if len(others) == 0 {
		return nil
	}
	if len(own) == 0 {
		return new(*metricAmong(routes, index) - 1 + room)
	}
	place := slices.Min(own)
	if first := slices.Min(others); place <= first {
		place = max(0, min(place, first-room))
	} else {
		place = max(place, first+room)
	}
	return &place
}

func metricAmong(routes []netlink.Route, index int) *int {
	if len(routes) == 0 || slices.ContainsFunc(routes, func(r netlink.Route) bool { return r.LinkIndex == index }) {
		return nil
	}
	after := slices.MaxFunc(routes, func(a, b netlink.Route) int { return a.Priority - b.Priority }).Priority + 1
	return &after
}

// setMTUPlatform sets the MTU on Linux using netlink.
func setMTUPlatform(iface string, mtu int) error {
	// Validate interface name
	if err := validation.ValidateInterface(iface); err != nil {
		return fmt.Errorf("invalid interface: %w", err)
	}

	// Get the link
	link, err := netlink.LinkByName(iface)
	if err != nil {
		return fmt.Errorf("interface not found: %w", err)
	}

	// Set the MTU
	if setErr := netlink.LinkSetMTU(link, mtu); setErr != nil {
		return fmt.Errorf("failed to set MTU: %w", setErr)
	}

	return nil
}
