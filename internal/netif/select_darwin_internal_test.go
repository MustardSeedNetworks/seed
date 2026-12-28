//go:build darwin

package netif

import (
	"slices"
	"syscall"
	"testing"

	"golang.org/x/net/route"
)

func TestDefaultRouteLinksInTheOrderOfMacOS(t *testing.T) {
	t.Parallel()
	v4 := func(a byte) route.Addr { return &route.Inet4Addr{IP: [4]byte{a}} }
	message := func(index, flags int, to, mask route.Addr) route.Message {
		addrs := make([]route.Addr, syscall.RTAX_MAX)
		addrs[syscall.RTAX_DST], addrs[syscall.RTAX_NETMASK] = to, mask
		return &route.RouteMessage{Index: index, Flags: flags, Addrs: addrs}
	}
	got := defaultRouteLinks([]route.Message{
		message(7, routeOfOneInterface, v4(0), v4(0)),
		message(9, 0, v4(0), v4(128)), // half of what a VPN puts over the default route
		message(8, syscall.RTF_HOST, v4(0), nil),
		message(4, 0, v4(0), v4(0)),
		message(5, 0, v4(10), v4(255)),
		message(6, routeOfOneInterface, &route.Inet6Addr{}, &route.Inet6Addr{}),
	})
	if want := []int{4, 7, 6}; !slices.Equal(got, want) {
		t.Errorf("links = %v, want %v", got, want)
	}
}
