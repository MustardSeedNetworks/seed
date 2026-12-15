//go:build windows

package wifi

import "testing"

// Windows 11 24H2 prints Band and Rssi; Windows 10 prints neither and names
// the access point "BSSID" rather than "AP BSSID".
const (
	netshWindows11 = `
There is 1 interface on the system:

    Name                   : Wi-Fi
    Description            : Intel(R) Wi-Fi 6E AX211 160MHz
    GUID                   : 5f0e5c7e-0000-0000-0000-000000000000
    Physical address       : 8c:17:59:00:00:01
    Interface type         : Primary
    State                  : connected
    SSID                   : lab-6e
    AP BSSID               : aa:bb:cc:dd:ee:01
    Band                   : 6 GHz
    Channel                : 37
    Connected Akm-cipher   : [ akm = 00-0f-ac:08, cipher = 00-0f-ac:04 ]
    Network type           : Infrastructure
    Radio type             : 802.11ax
    Authentication         : WPA3-Personal
    Cipher                 : CCMP
    Connection mode        : Auto Connect
    Receive rate (Mbps)    : 1729.4
    Transmit rate (Mbps)   : 1201
    Signal                 : 88%
    Rssi                   : -47
    Profile                : lab-6e
`
	netshWindows10 = `
    Name                   : Wi-Fi
    State                  : connected
    SSID                   : lab-2g
    BSSID                  : aa:bb:cc:dd:ee:02
    Network type           : Infrastructure
    Radio type             : 802.11n
    Authentication         : WPA2-Personal
    Channel                : 6
    Receive rate (Mbps)    : 72.2
    Transmit rate (Mbps)   : 0
    Signal                 : 50%
`
)

func TestParseNetshWlanOutput(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		output string
		want   Info
		wantRx *float64
		wantTx *float64
	}{
		{
			name:   "Windows 11 6 GHz with Rssi",
			output: netshWindows11,
			want: Info{
				SSID: "lab-6e", BSSID: "aa:bb:cc:dd:ee:01", Signal: -47,
				Channel: 37, Frequency: 6135, Security: "WPA3-Personal",
			},
			wantRx: new(1729.4),
			wantTx: new(1201.0),
		},
		{
			name:   "Windows 10 2.4 GHz from the signal percentage",
			output: netshWindows10,
			want: Info{
				SSID: "lab-2g", BSSID: "aa:bb:cc:dd:ee:02", Signal: -65,
				Channel: 6, Frequency: 2437, Security: "WPA2-Personal",
			},
			wantRx: new(72.2),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := parseNetshWlanOutput(tt.output, "Wi-Fi")
			if got.SSID != tt.want.SSID || got.BSSID != tt.want.BSSID || got.Signal != tt.want.Signal ||
				got.Channel != tt.want.Channel || got.Frequency != tt.want.Frequency ||
				got.Security != tt.want.Security {
				t.Errorf("parsed %+v, want %+v", *got, tt.want)
			}
			assertRate(t, "RxRateMbps", got.RxRateMbps, tt.wantRx)
			assertRate(t, "TxRateMbps", got.TxRateMbps, tt.wantTx)
			if got.NoiseDBm != nil || got.TxRetries != nil {
				t.Errorf("netsh reports no noise floor or retry counter, got %v / %v", got.NoiseDBm, got.TxRetries)
			}
		})
	}
}

func TestParseNetshWlanOutputOtherInterface(t *testing.T) {
	t.Parallel()
	if got := parseNetshWlanOutput(netshWindows11, "Wi-Fi 2"); got.SSID != "" {
		t.Fatalf("SSID = %q from another interface's block", got.SSID)
	}
}

func TestNetshFrequency(t *testing.T) {
	t.Parallel()
	tests := []struct {
		band    string
		channel int
		want    int
	}{
		{"6 GHz", 1, 5955},
		{"5 GHz", 36, 5180},
		{"2.4 GHz", 11, 2462},
		{"", 149, 5745},
		{"", 0, 0},
	}
	for _, tt := range tests {
		if got := netshFrequency(tt.band, tt.channel); got != tt.want {
			t.Errorf("netshFrequency(%q, %d) = %d, want %d", tt.band, tt.channel, got, tt.want)
		}
	}
}

func assertRate(t *testing.T, field string, got, want *float64) {
	t.Helper()
	if (got == nil) != (want == nil) || got != nil && *got != *want {
		t.Errorf("%s = %v, want %v", field, got, want)
	}
}
