// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package netif

import (
	"errors"
	"net/netip"
	"reflect"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/ifaddress"
	"github.com/MustardSeedNetworks/seed/internal/platform/linuxnet"
)

func TestWhatAnInterfaceIsSetTo(t *testing.T) {
	var (
		leased = netip.MustParsePrefix("192.0.2.20/24")
		first  = netip.MustParsePrefix("192.0.2.10/24")
		router = []netip.Addr{netip.MustParseAddr("192.0.2.1")}
		server = []netip.Addr{netip.MustParseAddr("192.0.2.53")}
	)
	static := Settings{
		Mode:    ModeStatic,
		Address: "192.0.2.10", Netmask: "255.255.255.0", Gateway: "192.0.2.1", DNS: []string{"192.0.2.53"},
	}
	for name, tc := range map[string]struct {
		now  systemSettings
		want Settings
	}{
		"DHCP": {systemSettings{
			addresses: []netip.Prefix{leased}, lease: leased.Addr(), gateways: router, dns: server,
		}, Settings{Mode: ModeDHCP}},
		"fixed": {systemSettings{addresses: []netip.Prefix{first}, gateways: router, dns: server}, static},
		"DHCP with an address of the system's configuration": {systemSettings{
			addresses: []netip.Prefix{leased, first}, lease: leased.Addr(),
			gateways: router, dns: server,
		}, Settings{Mode: ModeDHCP}},
		"no address": {systemSettings{}, Settings{}},
	} {
		if got := tc.now.shown(); got.Mode != tc.want.Mode ||
			!reflect.DeepEqual(got.StaticIPConfig, tc.want.StaticIPConfig) {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
	}
}

// Few systems have a network manager run the loopback interface.
func TestAnInterfaceSaysThatItCannotBeSet(t *testing.T) {
	if _, err := linuxnet.Of(t.Context(), "lo"); err == nil {
		t.Skip("a network manager runs it here")
	}
	settings, err := settingsPlatform("lo")
	if err != nil || settings.Mode != ModeOther ||
		!errors.Is(settings.NoDHCP, ifaddress.ErrNoManager) || !errors.Is(settings.NoStatic, ErrNotPossible) {
		t.Errorf("%+v, %v", settings, err)
	}
}
