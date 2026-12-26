package netif

import "testing"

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
			m := &Manager{interfaces: map[string]*InterfaceInfo{}}
			for _, name := range tt.addressed {
				m.interfaces[name] = &InterfaceInfo{Type: kinds[name], Up: true, Addresses: []string{"192.0.2.7/24"}}
			}
			for _, name := range tt.bare {
				m.interfaces[name] = &InterfaceInfo{Type: kinds[name], Up: true}
			}
			c := m.candidatesByType()
			c.setSoftwareApart(m.interfaces, tt.routes)
			if got := c.selectBest(); got != tt.want {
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
