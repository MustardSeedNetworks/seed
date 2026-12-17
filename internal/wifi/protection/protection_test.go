package protection_test

import (
	"testing"

	"github.com/MustardSeedNetworks/foundation/pkg/dot11"

	"github.com/MustardSeedNetworks/seed/internal/wifi/protection"
)

func TestClassify(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		p    dot11.Protection
		want protection.Suite
	}{
		{"open", dot11.Protection{}, protection.Open},
		{"wep", dot11.Protection{Privacy: true}, protection.WEP},
		{"wpa1", dot11.Protection{Privacy: true, WPA: true}, protection.WPA},
		{"rsn outranks wpa1", dot11.Protection{WPA: true, RSN: true, AKMs: []dot11.AKM{dot11.AKMPSK}}, protection.WPA2},
		{"rsn truncated before akms", dot11.Protection{RSN: true}, protection.WPA2},
		{"wpa2 enterprise", dot11.Protection{RSN: true, AKMs: []dot11.AKM{dot11.AKM8021X}}, protection.WPA2},
		{"wpa2 psk-sha256", dot11.Protection{RSN: true, AKMs: []dot11.AKM{dot11.AKMPSKSHA256}}, protection.WPA2},
		{"wpa3 sae", dot11.Protection{RSN: true, AKMs: []dot11.AKM{dot11.AKMSAE}}, protection.WPA3},
		{"wpa3 sae-ext-key", dot11.Protection{RSN: true, AKMs: []dot11.AKM{dot11.AKMSAEExt}}, protection.WPA3},
		{"wpa3 ft-sae-ext-key", dot11.Protection{RSN: true, AKMs: []dot11.AKM{dot11.AKMFTSAEExt}}, protection.WPA3},
		{"owe", dot11.Protection{RSN: true, AKMs: []dot11.AKM{dot11.AKMOWE}}, protection.WPA3},
		{"suite b 192", dot11.Protection{RSN: true, AKMs: []dot11.AKM{dot11.AKM8021XSuiteB192}}, protection.WPA3},
		{
			"sae beside psk-sha256",
			dot11.Protection{RSN: true, AKMs: []dot11.AKM{dot11.AKMPSKSHA256, dot11.AKMSAE}},
			protection.WPA2WPA3,
		},
		{"ft 802.1x sha384", dot11.Protection{RSN: true, AKMs: []dot11.AKM{dot11.AKMFT8021XSHA384}}, protection.WPA3},
		{"transition", dot11.Protection{RSN: true, AKMs: []dot11.AKM{dot11.AKMPSK, dot11.AKMSAE}}, protection.WPA2WPA3},
		{
			"ft transition",
			dot11.Protection{RSN: true, AKMs: []dot11.AKM{dot11.AKMFTPSK, dot11.AKMFTSAE}},
			protection.WPA2WPA3,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := protection.Classify(tt.p); got != tt.want {
				t.Errorf("Classify(%+v) = %v, want %v", tt.p, got, tt.want)
			}
		})
	}
}

func TestSuiteString(t *testing.T) {
	t.Parallel()
	want := map[protection.Suite]string{
		protection.Unknown: "Unknown", protection.Open: "Open", protection.WEP: "WEP",
		protection.WPA: "WPA", protection.WPA2: "WPA2", protection.WPA3: "WPA3",
		protection.WPA2WPA3: "WPA2/WPA3", protection.Suite(99): "Unknown",
	}
	for s, w := range want {
		if got := s.String(); got != w {
			t.Errorf("Suite(%d).String() = %q, want %q", s, got, w)
		}
	}
}
