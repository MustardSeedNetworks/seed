package netif_test

import (
	"runtime"
	"slices"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/netif"
)

// D-SEED-140: Seed stayed bound to en1, an inactive Thunderbolt port that was
// up but had no link and no IPv4 address, and every wired scan failed behind a
// generic error. Usability names what is wrong; ActiveInterfaces names what to
// switch to.
func usabilityFixture() map[string]*netif.InterfaceInfo {
	return map[string]*netif.InterfaceInfo{
		"en0": {
			Name: "en0", Type: netif.InterfaceTypeWiFi, Up: true, Running: true,
			Addresses: []string{"fe80::1/64", "192.168.1.20/24"},
		},
		"en1": {Name: "en1", Type: netif.InterfaceTypeEthernet, Up: true},
		"en2": {Name: "en2", Type: netif.InterfaceTypeEthernet},
		"en3": {
			Name: "en3", Type: netif.InterfaceTypeEthernet, Up: true, Running: true,
			Addresses: []string{"fe80::3/64"},
		},
		"en4": {
			Name: "en4", Type: netif.InterfaceTypeEthernet, Up: true, Running: true,
			Addresses: []string{"10.0.0.4/8"},
		},
		"lo0": {
			Name: "lo0", Type: netif.InterfaceTypeLoopback, Up: true, Running: true,
			Addresses: []string{"127.0.0.1/8"},
		},
		"utun0": {
			Name: "utun0", Type: netif.InterfaceTypeOther, Up: true, Running: true,
			Addresses: []string{"100.64.0.1/32"},
		},
	}
}

func TestUsability(t *testing.T) {
	mgr := netif.CreateManagerWithInterfaces(usabilityFixture())

	tests := []struct {
		name string
		want netif.Unusable
	}{
		{"en0", ""},
		{"en1", netif.UnusableNoLink},
		{"en2", netif.UnusableDown},
		{"en3", netif.UnusableNoIPv4},
		{"en4", ""},
		// The E2E daemon runs on loopback; it has an address, so no notice.
		{"lo0", ""},
		{"en9", netif.UnusableMissing},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := mgr.Usability(tc.name); got != tc.want {
				t.Errorf("Usability(%q) = %q, want %q", tc.name, got, tc.want)
			}
		})
	}
}

func TestActiveInterfacesOffersWhatCanBeChosen(t *testing.T) {
	mgr := netif.CreateManagerWithInterfaces(usabilityFixture())

	got := mgr.ActiveInterfaces()
	want := []string{"en0", "en4"}
	if runtime.GOOS == "windows" {
		want = append(want, "utun0") // see TestOffered
	}
	if !slices.Equal(got, want) {
		t.Errorf("ActiveInterfaces() = %v, want %v", got, want)
	}
}
