//go:build darwin

package wifi_test

import (
	"testing"

	"github.com/MustardSeedNetworks/foundation/pkg/corewlan"

	"github.com/MustardSeedNetworks/seed/internal/wifi"
	"github.com/MustardSeedNetworks/seed/internal/wifi/wifihelper"
)

// The link readings reach Info on both paths, and CoreWLAN's 0 is absent.
func TestObserveDarwinLinkReadings(t *testing.T) {
	t.Parallel()
	denied := func() (*corewlan.Network, error) { return nil, corewlan.ErrLocationDenied }
	tests := []struct {
		name      string
		current   func() (*corewlan.Network, error)
		helper    wifi.Helper
		wantNoise *int
		wantWidth *int
	}{
		{
			name: "direct read",
			current: func() (*corewlan.Network, error) {
				return &corewlan.Network{
					SSID:         "lab",
					RSSI:         -55,
					Noise:        -91,
					ChannelWidth: 80,
					Channel:      44,
					Band:         5,
				}, nil
			},
			wantNoise: new(-91),
			wantWidth: new(80),
		},
		{
			name:    "via the helper",
			current: denied,
			helper: observationHelper{network: wifihelper.Network{
				SSID: "lab", RSSI: -55, Noise: -88, ChannelWidth: 40, Channel: 6, Band: 2,
			}},
			wantNoise: new(-88),
			wantWidth: new(40),
		},
		{
			name: "unreported readings stay absent",
			current: func() (*corewlan.Network, error) {
				return &corewlan.Network{SSID: "lab", RSSI: -55, Channel: 44, Band: 5}, nil
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := wifi.ObserveCurrentForTest(tt.current, tt.helper)
			if got.Info == nil {
				t.Fatalf("observation = %+v, want an association", got)
			}
			assertIntPtr(t, "NoiseDBm", got.Info.NoiseDBm, tt.wantNoise)
			assertIntPtr(t, "ChannelWidthMHz", got.Info.ChannelWidthMHz, tt.wantWidth)
		})
	}
}

func assertIntPtr(t *testing.T, field string, got, want *int) {
	t.Helper()
	if (got == nil) != (want == nil) || got != nil && *got != *want {
		t.Errorf("%s = %v, want %v", field, got, want)
	}
}
