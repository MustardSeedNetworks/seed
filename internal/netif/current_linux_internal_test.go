// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package netif

import (
	"net/netip"
	"testing"
)

func TestWhatCountsAsPutBack(t *testing.T) {
	var (
		leased  = netip.MustParsePrefix("10.77.0.20/24")
		another = netip.MustParsePrefix("10.77.0.21/24")
		fixed   = netip.MustParsePrefix("10.77.0.60/24")
		router  = netip.MustParseAddr("10.77.0.1")
		other   = netip.MustParseAddr("10.77.0.2")
	)
	dhcp := func(address netip.Prefix, gateways ...netip.Addr) systemSettings {
		return systemSettings{addresses: []netip.Prefix{address}, lease: address.Addr(), gateways: gateways}
	}
	static := func(gateways ...netip.Addr) systemSettings {
		return systemSettings{addresses: []netip.Prefix{fixed}, gateways: gateways}
	}
	for name, tc := range map[string]struct {
		before, now systemSettings
		want        bool
	}{
		"the same lease":           {dhcp(leased, router), dhcp(leased, router), true},
		"another address by DHCP":  {dhcp(leased, router), dhcp(another, router), true},
		"DHCP without its gateway": {dhcp(leased, router), dhcp(leased), false},
		"fixed where DHCP was":     {dhcp(leased, router), systemSettings{addresses: []netip.Prefix{leased}, gateways: []netip.Addr{router}}, false},
		"the change is still there": {dhcp(leased), systemSettings{
			addresses: []netip.Prefix{leased, fixed}, lease: leased.Addr(),
		}, false},
		"the same fixed address": {static(router), static(router), true},
		"another DNS server": {static(router), systemSettings{
			addresses: static().addresses, gateways: static(router).gateways, dns: []netip.Addr{router},
		}, false},
		"another gateway":         {static(router), static(other), false},
		"DHCP where fixed was":    {static(router), dhcp(leased, router), false},
		"no address before":       {systemSettings{}, systemSettings{}, true},
		"DHCP answered meanwhile": {systemSettings{}, dhcp(leased, router), true},
	} {
		if got := tc.before.isBack(tc.now); got != tc.want {
			t.Errorf("%s: %t, want %t", name, got, tc.want)
		}
	}
}

func TestWhatCountsAsDHCP(t *testing.T) {
	leased, fixed := netip.MustParsePrefix("10.77.0.20/24"), netip.MustParsePrefix("10.77.0.60/24")
	other := netip.MustParsePrefix("10.77.0.61/24")
	lease := func(beside ...netip.Prefix) systemSettings {
		return systemSettings{addresses: append(beside, leased), lease: leased.Addr()}
	}
	with := func(s systemSettings, profile ...netip.Prefix) systemSettings {
		s.profile = profile
		return s
	}
	for name, tc := range map[string]struct {
		now  systemSettings
		want bool
	}{
		"an address from DHCP":              {now: lease(), want: true},
		"a fixed one beside it":             {now: lease(fixed)},
		"the profile's beside it":           {with(lease(fixed), fixed), true},
		"another than the profile's":        {now: with(lease(other), fixed)},
		"one more than the profile's":       {now: with(lease(fixed, other), fixed)},
		"without the profile's":             {now: with(lease(), fixed)},
		"only the profile's, not from DHCP": {now: systemSettings{addresses: []netip.Prefix{fixed}, profile: []netip.Prefix{fixed}}},
		"none":                              {},
	} {
		if got := tc.now.onDHCP(); got != tc.want {
			t.Errorf("%s: %t", name, got)
		}
	}
}
