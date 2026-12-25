// SPDX-License-Identifier: BUSL-1.1

//go:build windows

package netif

import (
	"net/netip"
	"reflect"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/platform/winnet"
)

func TestWhatAnAdapterIsSetTo(t *testing.T) {
	servers := []string{"192.0.2.53"}
	fixed := StaticIPConfig{Address: "192.0.2.10", Netmask: "255.255.255.0", DNS: servers}
	routed := fixed
	routed.Gateway = "192.0.2.1"
	for name, tc := range map[string]struct {
		saved savedConfig
		want  Settings
	}{
		"DHCP":  {savedConfig{DHCP: true}, Settings{Mode: ModeDHCP}},
		"fixed": {savedConfig{StaticIPConfig: fixed}, Settings{Mode: ModeStatic, StaticIPConfig: fixed}},
		"fixed with a gateway": {
			savedConfig{StaticIPConfig: fixed, Gateways: []savedGateway{{Addr: netip.MustParseAddr("192.0.2.1")}}},
			Settings{Mode: ModeStatic, StaticIPConfig: routed},
		},
	} {
		if got := tc.saved.shown(); got.Mode != tc.want.Mode ||
			!reflect.DeepEqual(got.StaticIPConfig, tc.want.StaticIPConfig) {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
	}
}

// The adapters of this computer.
func TestTheSettingsOfRealAdapters(t *testing.T) {
	adapters, err := winnet.Adapters()
	if err != nil {
		t.Fatal(err)
	}
	compared := 0
	for _, adapter := range adapters {
		if !adapter.Up || !adapter.DHCP && len(adapter.FixedIPv4) == 0 {
			continue
		}
		m, managerErr := NewManager(adapter.Name)
		if managerErr != nil {
			t.Fatal(managerErr)
		}
		got, readErr := m.Settings(adapter.Name)
		if readErr != nil {
			t.Logf("%s: %v", adapter.Name, readErr)
			continue
		}
		compared++
		if (got.Mode == ModeDHCP) != adapter.DHCP {
			t.Errorf("%s: %+v, Windows says DHCP %t", adapter.Name, got, adapter.DHCP)
		}
		if !adapter.DHCP && got.Address != adapter.FixedIPv4[0].Addr().String() {
			t.Errorf("%s: %+v, Windows says %v", adapter.Name, got, adapter.FixedIPv4)
		}
	}
	if compared == 0 {
		t.Error("no adapter was compared")
	}
}
