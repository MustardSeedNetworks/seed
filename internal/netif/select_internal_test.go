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
