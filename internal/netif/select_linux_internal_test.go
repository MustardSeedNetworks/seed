//go:build linux

package netif

import (
	"net"
	"slices"
	"testing"

	"github.com/vishvananda/netlink"
)

func TestDefaultRouteLinksByMetric(t *testing.T) {
	t.Parallel()
	network := func(cidr string) *net.IPNet {
		_, n, err := net.ParseCIDR(cidr)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	got := defaultRouteLinks([]netlink.Route{
		{LinkIndex: 3, Dst: network("0.0.0.0/0"), Priority: 500},
		{LinkIndex: 9, Dst: network("0.0.0.0/1")},
		{LinkIndex: 8, Dst: network("10.0.0.0/8")},
		{Priority: 200, MultiPath: []*netlink.NexthopInfo{{LinkIndex: 4}, {LinkIndex: 5}}},
		{LinkIndex: 2, Priority: 100},
	})
	if want := []int{2, 4, 5, 3}; !slices.Equal(got, want) {
		t.Errorf("links = %v, want %v", got, want)
	}
}
