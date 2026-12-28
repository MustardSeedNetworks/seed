package netif

import (
	"net"
	"slices"
	"syscall"

	"golang.org/x/net/route"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// routeOfOneInterface is RTF_IFSCOPE: only what is sent on that interface uses the route.
// macOS has one default route without it, that of the service it prefers.
const routeOfOneInterface = 0x1000000

// defaultRouteInterfaces are those with a default route, the one macOS prefers first and
// those for IPv4 before those for IPv6.
func defaultRouteInterfaces() []string {
	var names []string
	for _, family := range []int{syscall.AF_INET, syscall.AF_INET6} {
		rib, err := route.FetchRIB(family, syscall.NET_RT_DUMP, 0)
		var messages []route.Message
		if err == nil {
			messages, err = route.ParseRIB(syscall.NET_RT_DUMP, rib)
		}
		if err != nil {
			logging.GetLogger().Warn("reading the default routes failed", "error", err)
			continue
		}
		for _, index := range defaultRouteLinks(messages) {
			// One that is gone since the routes were read is no candidate either.
			if iface, ifaceErr := net.InterfaceByIndex(index); ifaceErr == nil {
				names = append(names, iface.Name)
			}
		}
	}
	return names
}

func defaultRouteLinks(messages []route.Message) []int {
	var preferred, scoped []int
	for _, message := range messages {
		m, ok := message.(*route.RouteMessage)
		if !ok || !isDefaultRoute(m) {
			continue
		}
		if m.Flags&routeOfOneInterface == 0 {
			preferred = append(preferred, m.Index)
		} else {
			scoped = append(scoped, m.Index)
		}
	}
	return slices.Concat(preferred, scoped)
}

// isDefaultRoute is false for a host route, which has no mask, and for the two halves
// that a VPN puts over the default route: only the mask tells 0.0.0.0/1 from 0.0.0.0/0.
func isDefaultRoute(m *route.RouteMessage) bool {
	return m.Flags&syscall.RTF_HOST == 0 && len(m.Addrs) > syscall.RTAX_NETMASK &&
		isZero(m.Addrs[syscall.RTAX_DST]) && isZero(m.Addrs[syscall.RTAX_NETMASK])
}

func isZero(addr route.Addr) bool {
	switch a := addr.(type) {
	case *route.Inet4Addr:
		return a.IP == [4]byte{}
	case *route.Inet6Addr:
		return a.IP == [16]byte{}
	}
	return false
}
