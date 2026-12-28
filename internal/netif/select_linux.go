package netif

import (
	"cmp"
	"slices"

	"github.com/vishvananda/netlink"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// defaultRouteInterfaces are those with a default route, the one with the lowest metric
// first and those for IPv4 before those for IPv6.
func defaultRouteInterfaces() []string {
	var names []string
	for _, family := range []int{netlink.FAMILY_V4, netlink.FAMILY_V6} {
		routes, err := netlink.RouteList(nil, family)
		if err != nil {
			logging.GetLogger().Warn("reading the default routes failed", "error", err)
			continue
		}
		for _, index := range defaultRouteLinks(routes) {
			// One that is gone since the routes were read is no candidate either.
			if link, linkErr := netlink.LinkByIndex(index); linkErr == nil {
				names = append(names, link.Attrs().Name)
			}
		}
	}
	return names
}

func defaultRouteLinks(routes []netlink.Route) []int {
	routes = slices.SortedStableFunc(slices.Values(routes), func(a, b netlink.Route) int {
		return cmp.Compare(a.Priority, b.Priority)
	})
	var links []int
	for _, route := range routes {
		if route.Dst != nil {
			if ones, _ := route.Dst.Mask.Size(); ones != 0 {
				continue
			}
		}
		if len(route.MultiPath) == 0 {
			links = append(links, route.LinkIndex)
		}
		for _, hop := range route.MultiPath {
			links = append(links, hop.LinkIndex)
		}
	}
	return links
}
