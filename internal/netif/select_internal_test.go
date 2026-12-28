package netif

import (
	"slices"
	"testing"
)

// TestSoftwareComesAfterHardware is the choice on Windows, where an adapter of no known
// type has no hardware.
func TestSoftwareComesAfterHardware(t *testing.T) {
	t.Parallel()
	const wired, radio, wsl, hyperV, vpn = "Ethernet", "Wi-Fi", "vEthernet (WSL)", "vEthernet (LAN)", "Office VPN"
	kinds := map[string]InterfaceType{
		wired: InterfaceTypeEthernet, radio: InterfaceTypeWiFi,
		wsl: InterfaceTypeOther, hyperV: InterfaceTypeOther, vpn: InterfaceTypeOther,
	}
	for _, tt := range []struct {
		name      string
		addressed []string
		bare      []string // up, without an address
		routes    []string
		want      string
	}{
		{"Wi-Fi and WSL", []string{wsl, radio}, nil, []string{radio}, radio},
		{"wired and WSL", []string{wsl, wired}, nil, []string{wired}, wired},
		{"wired, Wi-Fi and WSL", []string{wsl, radio, wired}, nil, []string{wired, radio}, wired},
		{"VPN over Wi-Fi", []string{vpn, radio}, nil, []string{vpn, radio}, radio},
		{"Hyper-V switch on the network card", []string{wsl, hyperV}, []string{wired}, []string{hyperV}, hyperV},
		{"two default routes", []string{wsl, hyperV, vpn}, []string{wired}, []string{vpn, hyperV}, vpn},
		{"no default route", []string{wsl, hyperV}, []string{wired}, nil, hyperV},
		{"no address at all", nil, []string{radio, wired, wsl}, nil, wired},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			interfaces := map[string]*InterfaceInfo{}
			for _, name := range tt.addressed {
				interfaces[name] = &InterfaceInfo{Type: kinds[name], Up: true, Addresses: []string{"192.0.2.7/24"}}
			}
			for _, name := range tt.bare {
				interfaces[name] = &InterfaceInfo{Type: kinds[name], Up: true}
			}
			found := candidates(interfaces, nil, func(string) bool { return false })
			order(found, tt.routes)
			if got := found[0].name; got != tt.want {
				t.Errorf("chose %q, want %q", got, tt.want)
			}
		})
	}
}

func TestApprovedThenTheBestRoute(t *testing.T) {
	t.Parallel()
	const address = "192.0.2.7/24"
	for _, tt := range []struct {
		name                        string
		wired, radio, other, bare   []string // bare is wired, up and without an address
		preferred, approved, routes []string
		want                        string
	}{
		{
			name:  "Linux, the VLAN is first by name and the approved one has the better route",
			wired: []string{"eth0.200", "eth1"}, bare: []string{"eth0"},
			approved: []string{"eth1"}, routes: []string{"eth1", "eth0.200"}, want: "eth1",
		},
		{
			name:  "Linux, the approved one has the worse route",
			wired: []string{"eth0", "eth1"}, approved: []string{"eth1"}, routes: []string{"eth0", "eth1"}, want: "eth1",
		},
		{
			name:  "Linux, none is approved",
			wired: []string{"eth0.200", "eth1"}, routes: []string{"eth1", "eth0.200"}, want: "eth1",
		},
		{
			name:  "Linux, both are approved",
			wired: []string{"eth0", "eth1"}, approved: []string{"eth0", "eth1"}, routes: []string{"eth1"}, want: "eth1",
		},
		{
			name:  "Linux, the approved one has no address",
			wired: []string{"eth1"}, bare: []string{"eth0"}, approved: []string{"eth0"}, want: "eth1",
		},
		{
			name:  "macOS, approved Wi-Fi and a cable with the better route",
			wired: []string{"en7"}, radio: []string{"en0"}, approved: []string{"en0"}, routes: []string{"en7", "en0"}, want: "en0",
		},
		{
			name:  "macOS, a cable without a route",
			wired: []string{"en7"}, radio: []string{"en0"}, routes: []string{"en0"}, want: "en0",
		},
		{
			name:  "macOS, a VPN has the default route",
			radio: []string{"en0"}, other: []string{"utun4"}, routes: []string{"utun4", "en0"}, want: "en0",
		},
		{
			name:  "Windows, the approved one is a Hyper-V switch",
			wired: []string{"Ethernet"}, other: []string{"vEthernet (LAN)", "vEthernet (WSL)"},
			approved: []string{"vEthernet (LAN)"}, routes: []string{"Ethernet"}, want: "vEthernet (LAN)",
		},
		{
			name:  "Windows, the second adapter has the route",
			wired: []string{"Ethernet", "Ethernet 2"}, routes: []string{"Ethernet 2"}, want: "Ethernet 2",
		},
		{
			name:  "one that the settings prefer, before the route",
			wired: []string{"eth0", "eth1"}, preferred: []string{"eth0"}, routes: []string{"eth1"}, want: "eth0",
		},
		{
			name:  "approved before one that the settings prefer",
			wired: []string{"eth0", "eth1"}, preferred: []string{"eth0"}, approved: []string{"eth1"}, want: "eth1",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			interfaces := map[string]*InterfaceInfo{}
			add := func(names []string, kind InterfaceType, addresses ...string) {
				for _, name := range names {
					interfaces[name] = &InterfaceInfo{Type: kind, Up: true, Addresses: addresses}
				}
			}
			add(tt.wired, InterfaceTypeEthernet, address)
			add(tt.radio, InterfaceTypeWiFi, address)
			add(tt.other, InterfaceTypeOther, address)
			add(tt.bare, InterfaceTypeEthernet)
			found := candidates(
				interfaces,
				tt.preferred,
				func(name string) bool { return slices.Contains(tt.approved, name) },
			)
			order(found, tt.routes)
			if got := found[0].name; got != tt.want {
				t.Errorf("chose %q, want %q", got, tt.want)
			}
		})
	}
}

// TestOffered: with the network card's address on a Hyper-V switch and Wi-Fi joined, the
// wired side can still be chosen on Windows. An adapter that carries nothing stays out.
func TestOffered(t *testing.T) {
	t.Parallel()
	address := []string{"192.0.2.7/24"}
	for name, tt := range map[string]struct {
		info               InterfaceInfo
		windows, elsewhere bool
	}{
		"Wi-Fi":              {InterfaceInfo{Type: InterfaceTypeWiFi, Up: true, Addresses: address}, true, true},
		"network card":       {InterfaceInfo{Type: InterfaceTypeEthernet, Up: true}, true, true},
		"vEthernet (LAN)":    {InterfaceInfo{Type: InterfaceTypeOther, Up: true, Addresses: address}, true, false},
		"VPN that is off":    {InterfaceInfo{Type: InterfaceTypeOther, Addresses: address}, false, false},
		"without an address": {InterfaceInfo{Type: InterfaceTypeOther, Up: true}, false, false},
		"loopback":           {InterfaceInfo{Type: InterfaceTypeLoopback, Up: true, Addresses: address}, false, false},
	} {
		if got := offered(&tt.info, true); got != tt.windows {
			t.Errorf("%s on Windows = %v", name, got)
		}
		if got := offered(&tt.info, false); got != tt.elsewhere {
			t.Errorf("%s elsewhere = %v", name, got)
		}
	}
}
