// SPDX-License-Identifier: BUSL-1.1

//go:build darwin

package netif

import (
	"reflect"
	"testing"
)

func TestWhatANetworkServiceIsSetTo(t *testing.T) {
	servers := []string{"192.0.2.53"}
	for name, tc := range map[string]struct {
		set  systemSettings
		want Settings
	}{
		"DHCP":  {systemSettings{Method: methodDHCP, DNS: servers}, Settings{Mode: ModeDHCP, DNS: servers}},
		"BOOTP": {systemSettings{Method: methodBOOTP}, Settings{Mode: ModeDHCP}},
		"fixed": {
			systemSettings{
				Method: methodManual, Addresses: []string{"192.0.2.10", "192.0.2.11"},
				Masks: []string{"255.255.255.0", "255.255.255.0"}, Router: "192.0.2.1", DNS: servers,
			},
			Settings{
				Mode:    ModeStatic,
				Address: "192.0.2.10", Netmask: "255.255.255.0", Gateway: "192.0.2.1", DNS: servers,
			},
		},
		"DHCP with a fixed address": {systemSettings{Method: methodInform, Addresses: []string{"192.0.2.10"}}, Settings{}},
		"off":                       {systemSettings{Method: methodOff}, Settings{}},
	} {
		if got := tc.set.shown(); got.Mode != tc.want.Mode ||
			!reflect.DeepEqual(got.StaticIPConfig, tc.want.StaticIPConfig) {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
	}
}
