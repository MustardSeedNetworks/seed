// SPDX-License-Identifier: BUSL-1.1

//go:build darwin

package netif

import (
	"errors"
	"testing"
)

const (
	serviceEn10 = "(1) Thunderbolt Ethernet Slot 0\n" +
		"(Hardware Port: Thunderbolt Ethernet Slot 0, Device: en10)\n\n"
	serviceEn1 = "(*) USB LAN (desk)\n(Hardware Port: USB 10/100/1G LAN, Device: en1)\n\n"
	serviceVPN = "(3) Office\n(Hardware Port: com.example.vpn, Device: )\n"
	listed     = "An asterisk (*) denotes that a network service is disabled.\n"
)

func TestServiceOfExactlyTheInterface(t *testing.T) {
	for name, tt := range map[string]struct {
		listing, iface, want string
		found                bool
	}{
		"en10 before en1": {listed + serviceEn10 + serviceEn1, "en1", "USB LAN (desk)", true},
		"en10":            {listed + serviceEn10 + serviceEn1, "en10", "Thunderbolt Ethernet Slot 0", true},
		"only en10":       {listed + serviceEn10 + serviceVPN, "en1", "", false},
		"no name":         {listed + serviceEn10 + serviceVPN, "", "", false},
	} {
		if got, found := serviceOf(tt.listing, tt.iface); found != tt.found || (found && got != tt.want) {
			t.Errorf("%s: %q %v, want %q %v", name, got, found, tt.want, tt.found)
		}
	}
}

// Asks the real computer for an interface it does not have.
func TestAnInterfaceWithoutAServiceIsNotChanged(t *testing.T) {
	for _, err := range []error{
		configureStaticIPPlatform("en9999", wantedConfig()), configureDHCPPlatform("en9999"),
	} {
		if !errors.Is(err, ErrNotPossible) {
			t.Errorf("error %v, want ErrNotPossible", err)
		}
	}
}
