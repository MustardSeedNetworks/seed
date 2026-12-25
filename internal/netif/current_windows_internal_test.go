// SPDX-License-Identifier: BUSL-1.1

//go:build windows

package netif

import (
	"errors"
	"net/netip"
	"reflect"
	"slices"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/platform/winnet"
)

func TestSettingsOfAnAdapterWithoutAnAddress(t *testing.T) {
	t.Parallel()
	// No cable, or no DHCP server answered yet.
	saved, err := settingsOf(winnet.Adapter{Name: "Ethernet", DHCP: true}, nil, []string{"10.1.0.53"})
	if err != nil || !saved.DHCP || len(saved.DNS) != 1 {
		t.Errorf("with DHCP: %+v, %v; want DHCP and the DNS server", saved, err)
	}
	if _, err = settingsOf(winnet.Adapter{Name: "Ethernet"}, nil, nil); !errors.Is(err, errNothingToRestore) {
		t.Errorf("without DHCP: %v, want %v", err, errNothingToRestore)
	}
}

// Such an address cannot be put back, so a change that failed is not called
// undone.
func TestAFixedAddressBesideDHCPCounts(t *testing.T) {
	t.Parallel()
	with := winnet.Adapter{
		Name:      "Ethernet",
		DHCP:      true,
		FixedIPv4: []netip.Prefix{netip.MustParsePrefix("10.1.0.5/24")},
	}
	without := with
	without.FixedIPv4 = nil
	before, err := settingsOf(with, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, err := settingsOf(without, nil, nil)
	if err != nil || sameSettings(before, after) {
		t.Errorf("%+v and %+v count as the same, %v", before, after, err)
	}
}

// The routes are read after the adapter and leave out one without a link.
func TestAMissingGatewayIsNotSaved(t *testing.T) {
	t.Parallel()
	gateway := netip.MustParseAddr("10.1.0.1")
	adapter := winnet.Adapter{
		Name: "Ethernet", Up: true, FixedIPv4: []netip.Prefix{netip.MustParsePrefix("10.1.0.5/24")},
		Gateways: []netip.Addr{netip.MustParseAddr("fe80::1%Ethernet"), gateway},
	}
	if saved, err := settingsOf(adapter, nil, nil); !errors.Is(err, errChanging) {
		t.Errorf("saved %+v, %v", saved, err)
	}
	routes := []winnet.Route{{Destination: netip.MustParsePrefix("0.0.0.0/0"), Gateway: gateway, Interface: "Ethernet"}}
	if saved, err := settingsOf(adapter, routes, nil); err != nil || len(saved.Gateways) != 1 {
		t.Errorf("saved %+v, %v", saved, err)
	}
}

func TestAnAddressIsConfirmedAsAWhole(t *testing.T) {
	t.Parallel()
	address, gateway := netip.MustParsePrefix("10.1.0.5/24"), netip.MustParseAddr("10.1.0.1")
	set := winnet.Adapter{Up: true, FixedIPv4: []netip.Prefix{address}, Gateways: []netip.Addr{gateway}}
	alter := func(change func(*winnet.Adapter)) winnet.Adapter {
		other := set
		change(&other)
		return other
	}
	for name, test := range map[string]struct {
		adapter winnet.Adapter
		gateway string
		want    bool
	}{
		"as asked for":   {set, "10.1.0.1", true},
		"no gateway":     {alter(func(a *winnet.Adapter) { a.Gateways = nil }), "", true},
		"old gateway":    {set, "", false},
		"other gateway":  {set, "10.1.0.2", false},
		"no link":        {alter(func(a *winnet.Adapter) { a.Up = false }), "10.1.0.1", false},
		"DHCP still on":  {alter(func(a *winnet.Adapter) { a.DHCP = true }), "10.1.0.1", false},
		"other mask":     {alter(func(a *winnet.Adapter) { a.FixedIPv4 = []netip.Prefix{netip.MustParsePrefix("10.1.0.5/16")} }), "10.1.0.1", false},
		"not checked":    {alter(func(a *winnet.Adapter) { a.Unchecked = []netip.Addr{address.Addr()} }), "10.1.0.1", false},
		"another beside": {alter(func(a *winnet.Adapter) { a.FixedIPv4 = append(a.FixedIPv4, address) }), "10.1.0.1", false},
	} {
		if done, err := hasAddress(address, test.gateway)(test.adapter); done != test.want || err != nil {
			t.Errorf("%s: %v, %v", name, done, err)
		}
	}
	used := alter(func(a *winnet.Adapter) { a.Duplicate = []netip.Addr{address.Addr()} })
	if done, err := hasAddress(address, "10.1.0.1")(used); done || !errors.Is(err, ErrAddressInUse) {
		t.Errorf("an address that another device has: %v, %v", done, err)
	}
}

func TestNothingIsBackBeforeItIsInUse(t *testing.T) {
	t.Parallel()
	address := netip.MustParsePrefix("10.1.0.5/24")
	back := hasSettings(&savedConfig{Address: "10.1.0.5", Netmask: "255.255.255.0"})
	for name, adapter := range map[string]winnet.Adapter{
		"no link":     {FixedIPv4: []netip.Prefix{address}},
		"not checked": {Up: true, FixedIPv4: []netip.Prefix{address}, Unchecked: []netip.Addr{address.Addr()}},
	} {
		if done, err := back(adapter); done || err != nil {
			t.Errorf("%s: %v, %v", name, done, err)
		}
	}
}

func TestSettingsOfAnAdapterKeepEveryGatewayMetric(t *testing.T) {
	t.Parallel()
	first, second := netip.MustParseAddr("10.1.0.1"), netip.MustParseAddr("10.2.0.1")
	every := netip.MustParsePrefix("0.0.0.0/0")
	saved, err := settingsOf(winnet.Adapter{
		Name:      "Ethernet",
		FixedIPv4: []netip.Prefix{netip.MustParsePrefix("10.1.0.5/24"), netip.MustParsePrefix("10.2.0.5/16")},
	}, []winnet.Route{
		{Destination: every, Gateway: first, Interface: "Wi-Fi", Metric: 1},
		{Destination: netip.MustParsePrefix("10.9.0.0/16"), Gateway: second, Interface: "Ethernet", Metric: 2},
		{Destination: every, Gateway: second, Interface: "Ethernet", Metric: 30},
		{Destination: every, Gateway: first, Interface: "Ethernet", Metric: 50},
		{Destination: netip.MustParsePrefix("::/0"), Gateway: netip.MustParseAddr("fe80::1"), Interface: "Ethernet"},
	}, []string{"10.1.0.53"})
	if err != nil {
		t.Fatal(err)
	}
	want := &savedConfig{
		Address: "10.1.0.5", Netmask: "255.255.255.0", DNS: []string{"10.1.0.53"},
		MoreAddresses: []netip.Prefix{netip.MustParsePrefix("10.2.0.5/16")},
		Gateways:      []savedGateway{{second, 30}, {first, 50}},
	}
	if !reflect.DeepEqual(saved, want) {
		t.Errorf("saved = %+v, want %+v", saved, want)
	}
}

func TestSameSettings(t *testing.T) {
	t.Parallel()
	first, second := netip.MustParseAddr("10.1.0.1"), netip.MustParseAddr("10.2.0.1")
	saved := func(change func(*savedConfig)) *savedConfig {
		c := &savedConfig{
			Address: "10.1.0.5", Netmask: "255.255.255.0", DNS: []string{"10.1.0.53", "10.1.0.54"},
			Gateways: []savedGateway{{first, 1}, {second, 5}},
		}
		change(c)
		return c
	}
	want := saved(func(*savedConfig) {})
	if !sameSettings(want, saved(func(c *savedConfig) { slices.Reverse(c.Gateways) })) {
		t.Error("the order of the gateways counts")
	}
	for name, change := range map[string]func(*savedConfig){
		"DHCP":             func(c *savedConfig) { c.DHCP = true },
		"address":          func(c *savedConfig) { c.Address = "10.1.0.6" },
		"netmask":          func(c *savedConfig) { c.Netmask = "255.255.0.0" },
		"order of DNS":     func(c *savedConfig) { slices.Reverse(c.DNS) },
		"gateway missing":  func(c *savedConfig) { c.Gateways = c.Gateways[:1] },
		"gateway metric":   func(c *savedConfig) { c.Gateways[0].Metric = 2 },
		"one address more": func(c *savedConfig) { c.MoreAddresses = []netip.Prefix{netip.MustParsePrefix("10.3.0.5/24")} },
	} {
		if sameSettings(want, saved(change)) {
			t.Errorf("%s: not seen", name)
		}
	}
}
