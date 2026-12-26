//go:build linux

package wifi

import (
	"bytes"
	"net"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/dot11"
	"github.com/MustardSeedNetworks/roots/pkg/nl80211"
	"github.com/mdlayher/wifi"
)

// element assembles one 802.11 information element.
func element(id byte, body ...byte) []byte { return append([]byte{id, byte(len(body))}, body...) }

// heOnly24 is what a Wi-Fi 6 AP on 2.4 GHz channel 6 advertises: HT
// capabilities and a 20 MHz HT Operation element, plus HE capabilities.
func heOnly24(ssid string) []byte {
	return bytes.Join([][]byte{
		element(0, []byte(ssid)...),
		element(3, 6),
		element(7, 'U', 'S', ' '),
		element(11, 0x02, 0x00, 0x2c, 0x00, 0x00),
		element(45, make([]byte, 26)...),
		element(61, append([]byte{6, 0x00}, make([]byte, 20)...)...),
		element(70, 0x73, 0, 0, 0, 0),
		element(255, append([]byte{35}, make([]byte, 20)...)...),
	}, nil)
}

// testBSSID is from the RFC 7042 documentation range.
func testBSSID() []byte { return []byte{0x00, 0x00, 0x5e, 0x00, 0x53, 0x01} }

func TestNetworkFromBSSDecodesInformationElements(t *testing.T) {
	seen := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	n := networkFromBSS(nl80211.BSS{
		BSSID: testBSSID(), FreqMHz: 2437, SignalMBm: -5400, HasSignalMBm: true,
		Capability: 0x0431, IEs: heOnly24("corp"),
	}, seen)
	checks := []struct {
		field     string
		got, want any
	}{
		{"SSID", n.SSID, "corp"},
		{"BSSID", n.BSSID, "00:00:5E:00:53:01"},
		{"Signal", n.Signal, -54},
		{"Channel", n.Channel, 6},
		{"Frequency", n.Frequency, 2437},
		{"Standard", n.Standard, dot11.Standard80211ax.String()},
		{"ChannelWidth", n.ChannelWidth, 20},
		{"HTMode", n.HTMode, "HE20"},
		{"CountryCode", n.CountryCode, "US"},
		{"HasBSSLoad", n.HasBSSLoad, true},
		{"ChannelUtil", n.ChannelUtil, 0x2c},
		{"AdvertisedStations", n.AdvertisedStations, 2},
		{"RRMNeighbor", n.RRMNeighbor, true},
		{"Security", n.Security, "WEP"}, // Privacy set in 0x0431, no RSN element
		{"IsDFS", n.IsDFS, false},
		{"NoiseFloor", n.NoiseFloor, 0},
		{"LastSeen", n.LastSeen, seen},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.field, c.got, c.want)
		}
	}
}

func TestNetworkFromBSS(t *testing.T) {
	hidden := element(0, 0, 0, 0, 0)
	// An RSN element offering PSK and SAE, with MFPC set: WPA3 transition mode.
	transition := bytes.Join([][]byte{
		element(0, 'w', '3'),
		element(48, 1, 0, 0x00, 0x0f, 0xac, 4, 1, 0, 0x00, 0x0f, 0xac, 4,
			2, 0, 0x00, 0x0f, 0xac, 2, 0x00, 0x0f, 0xac, 8, 0x80, 0x00),
	}, nil)
	tests := []struct {
		name  string
		bss   nl80211.BSS
		check func(t *testing.T, got *ScannedNetwork)
	}{
		{
			name: "beacon elements stand in when the probe response carried none",
			bss: nl80211.BSS{
				BSSID: testBSSID(), FreqMHz: 2437, SignalMBm: -6000, HasSignalMBm: true,
				BeaconIEs: heOnly24("beacon"),
			},
			check: func(t *testing.T, got *ScannedNetwork) {
				t.Helper()
				if got.SSID != "beacon" {
					t.Errorf("SSID = %q, want beacon", got.SSID)
				}
			},
		},
		{
			name: "unspecified signal maps onto dBm",
			bss:  nl80211.BSS{BSSID: testBSSID(), FreqMHz: 2437, SignalUnspec: 50, HasSignalUnspec: true, IEs: hidden},
			check: func(t *testing.T, got *ScannedNetwork) {
				t.Helper()
				if got.Signal != -65 {
					t.Errorf("Signal = %d, want -65", got.Signal)
				}
				if !got.Hidden || got.Security != "Open" {
					t.Errorf("hidden/security = %v/%s, want true/Open", got.Hidden, got.Security)
				}
			},
		},
		{
			name: "measured dBm wins over an unspecified figure",
			bss: nl80211.BSS{
				BSSID: testBSSID(), FreqMHz: 2437, SignalMBm: -4800, HasSignalMBm: true,
				SignalUnspec: 10, HasSignalUnspec: true, IEs: hidden,
			},
			check: func(t *testing.T, got *ScannedNetwork) {
				t.Helper()
				if got.Signal != -48 {
					t.Errorf("Signal = %d, want -48", got.Signal)
				}
			},
		},
		{
			name: "no signal reported ranks weakest",
			bss:  nl80211.BSS{BSSID: testBSSID(), FreqMHz: 2437, IEs: hidden},
			check: func(t *testing.T, got *ScannedNetwork) {
				t.Helper()
				if got.Signal != -100 {
					t.Errorf("Signal = %d, want -100", got.Signal)
				}
			},
		},
		{
			name: "DFS channel from the scan frequency, legacy 802.11a",
			bss: nl80211.BSS{
				BSSID:        testBSSID(),
				FreqMHz:      5260,
				SignalMBm:    -7000,
				HasSignalMBm: true,
				IEs:          element(0, 'x'),
			},
			check: func(t *testing.T, got *ScannedNetwork) {
				t.Helper()
				if !got.IsDFS || got.Channel != 52 || got.HTMode != "" {
					t.Errorf("DFS/channel/HTMode = %v/%d/%q, want true/52/empty",
						got.IsDFS, got.Channel, got.HTMode)
				}
			},
		},
		{
			name: "RSN transition mode",
			bss:  nl80211.BSS{BSSID: testBSSID(), FreqMHz: 5180, Capability: 0x0011, IEs: transition},
			check: func(t *testing.T, got *ScannedNetwork) {
				t.Helper()
				if got.Security != "WPA2/WPA3" || got.PMFRequired {
					t.Errorf("security/PMFRequired = %s/%v, want WPA2/WPA3/false", got.Security, got.PMFRequired)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.check(t, networkFromBSS(tt.bss, time.Now()))
		})
	}
}

func TestApplySurveyNoise(t *testing.T) {
	networks := []*ScannedNetwork{
		{Frequency: 2437, Signal: -50},
		{Frequency: 2462, Signal: -60},
		{Frequency: 5180, Signal: -70},
	}
	applySurveyNoise(networks, []*wifi.SurveyInfo{
		{Frequency: 2437, Noise: -92},
		{Frequency: 2462, Noise: 0}, // not measured on this channel
	})
	want := [][2]int{{-92, 42}, {0, 0}, {0, 0}}
	for i, n := range networks {
		if n.NoiseFloor != want[i][0] || n.SNR != want[i][1] {
			t.Errorf("network %d noise/SNR = %d/%d, want %d/%d", i, n.NoiseFloor, n.SNR, want[i][0], want[i][1])
		}
	}
}

func TestHTModeFor(t *testing.T) {
	tests := []struct {
		standard dot11.Standard
		width    int
		want     string
	}{
		{dot11.Standard80211n, 40, "HT40"},
		{dot11.Standard80211ac, 80, "VHT80"},
		{dot11.Standard80211ax, 20, "HE20"},
		{dot11.Standard80211be, 320, "EHT320"},
		{dot11.Standard80211g, 20, ""},
		{dot11.StandardUnknown, 0, ""},
	}
	for _, tt := range tests {
		if got := htModeFor(tt.standard, tt.width); got != tt.want {
			t.Errorf("htModeFor(%v, %d) = %q, want %q", tt.standard, tt.width, got, tt.want)
		}
	}
}

// What the kernel still holds from earlier is not passed off as heard now.
func TestNetworksKeepTheirAge(t *testing.T) {
	now := time.Now()
	bssid := net.HardwareAddr{0, 0, 0x5e, 0, 0x53, 1}
	table := []nl80211.BSS{
		{BSSID: bssid, FreqMHz: 2412, SeenAgo: time.Minute, HasSeenAgo: true},
		{BSSID: bssid, FreqMHz: 2412}, // age unknown
	}
	got := networksFrom(table, now)
	if len(got) != 2 || !got[0].LastSeen.Equal(now.Add(-time.Minute)) || !got[1].LastSeen.IsZero() {
		t.Errorf("got %d networks; want one heard a minute ago and one with no time", len(got))
	}
}
