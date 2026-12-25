// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package netif

import (
	"errors"
	"net/netip"
	"reflect"
	"testing"

	"github.com/vishvananda/netlink"

	"github.com/MustardSeedNetworks/seed/internal/platform/linuxnet"
)

// Neither network manager runs the loopback interface.
func TestAnInterfaceThatNoManagerRunsIsLeftAlone(t *testing.T) {
	if _, err := savedSettings("lo", nil); !errors.Is(err, ErrNoManager) || !errors.Is(err, ErrNotPossible) {
		t.Errorf("a change: %v", err)
	}
	static := &StaticIPConfig{Address: "127.0.0.2", Netmask: "255.0.0.0"}
	if err := configureStaticIPPlatform("lo", static); !errors.Is(err, ErrNoManager) {
		t.Errorf("a fixed address: %v", err)
	}
	if err := configureDHCPPlatform("lo"); !errors.Is(err, ErrNoManager) {
		t.Errorf("DHCP: %v", err)
	}
}

func TestWhatTheManagerIsAskedFor(t *testing.T) {
	fixed, err := fixedFrom(&StaticIPConfig{
		Address: "10.77.0.60", Netmask: "255.255.255.0", Gateway: "10.77.0.1", DNS: []string{"10.77.0.53"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := (linuxnet.Fixed{
		Addresses: []netip.Prefix{netip.MustParsePrefix("10.77.0.60/24")},
		Gateway:   netip.MustParseAddr("10.77.0.1"), DNS: []netip.Addr{netip.MustParseAddr("10.77.0.53")},
	}); !reflect.DeepEqual(fixed, want) {
		t.Errorf("%+v, want %+v", fixed, want)
	}
	for name, wrong := range map[string]StaticIPConfig{
		"address":    {Address: "10.77.0", Netmask: "255.255.255.0"},
		"netmask":    {Address: "10.77.0.60", Netmask: "255.0.255.0"},
		"gateway":    {Address: "10.77.0.60", Netmask: "255.255.255.0", Gateway: "router"},
		"zone":       {Address: "10.77.0.60", Netmask: "255.255.255.0", DNS: []string{"fe80::1%a,10.77.0.54"}},
		"family":     {Address: "2001:db8::60", Netmask: "255.255.255.0"},
		"mapped":     {Address: "10.77.0.60", Netmask: "255.255.255.0", Gateway: "::ffff:10.77.0.1"},
		"DNS server": {Address: "10.77.0.60", Netmask: "255.255.255.0", DNS: []string{"10.77.0.53 ipv4.routes"}},
	} {
		if _, err = fixedFrom(&wrong); err == nil {
			t.Errorf("took a wrong %s", name)
		}
	}
}

// A default route of Seed never goes ahead of another interface's, unless the
// interface had one there before.
func TestTheMetricOfAFixedAddress(t *testing.T) {
	const here, there = 7, 2
	route := func(index, metric int) netlink.Route {
		return netlink.Route{LinkIndex: index, Priority: metric}
	}
	for name, tc := range map[string]struct {
		routes []netlink.Route
		want   *int
	}{
		"no default route":       {nil, nil},
		"its own":                {[]netlink.Route{route(there, 100), route(here, 50)}, nil},
		"behind the others'":     {[]netlink.Route{route(there, 600), route(there, 100)}, new(601)},
		"behind one of metric 0": {[]netlink.Route{route(there, 0)}, new(1)},
	} {
		if got := metricAmong(tc.routes, here); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

func TestTheRouteKeepsItsPlace(t *testing.T) {
	t.Parallel()
	const here, there = 2, 3
	route := func(link, metric int) netlink.Route { return netlink.Route{LinkIndex: link, Priority: metric} }
	metric := func(m int) *int { return &m }
	for name, tc := range map[string]struct {
		routes []netlink.Route
		want   *int
	}{
		"none":                      {nil, nil},
		"the only one":              {[]netlink.Route{route(here, 100)}, nil},
		"a new one":                 {[]netlink.Route{route(there, 600)}, metric(602)},
		"behind":                    {[]netlink.Route{route(there, 100), route(here, 101)}, metric(102)},
		"before":                    {[]netlink.Route{route(here, 100), route(there, 101)}, metric(99)},
		"before, set by Seed":       {[]netlink.Route{route(here, 99), route(there, 101)}, metric(99)},
		"behind, set by Seed":       {[]netlink.Route{route(there, 100), route(here, 102)}, metric(102)},
		"before Wi-Fi":              {[]netlink.Route{route(here, 100), route(there, 600)}, metric(100)},
		"before, without internet":  {[]netlink.Route{route(here, 20100), route(there, 600)}, metric(100)},
		"behind one without":        {[]netlink.Route{route(there, 20100), route(here, 101)}, metric(102)},
		"between":                   {[]netlink.Route{route(there, 100), route(here, 101), route(4, 102)}, metric(102)},
		"the first of all, already": {[]netlink.Route{route(here, 0), route(there, 0)}, metric(0)},
	} {
		if got := placeAmong(tc.routes, here); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}
