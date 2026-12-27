package api

import (
	"encoding/json"
	"reflect"
	"runtime"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/wifi"
)

func TestWiFiObservationResponse(t *testing.T) {
	t.Parallel()
	withheldBy := "macos"
	if runtime.GOOS == "windows" {
		withheldBy = "windows"
	}
	tests := []struct {
		name        string
		observation wifi.Observation
		want        map[string]any
	}{
		{
			"associated",
			wifi.Observation{
				Status: wifi.StatusAssociated,
				Info:   &wifi.Info{SSID: "lab", Channel: 44, SignalDBm: new(-52)},
			},
			map[string]any{
				"interface": "en0",
				"wireless":  true,
				"status":    "associated",
				"connected": true,
				"ssid":      "lab",
				"channel":   float64(44),
				"signal":    float64(-52),
			},
		},
		{
			"link readings, with SNR derived from the noise floor",
			wifi.Observation{Status: wifi.StatusAssociated, Info: &wifi.Info{
				SSID: "lab", Channel: 36, Frequency: 5180, SignalDBm: new(-60),
				NoiseDBm: new(-92), ChannelWidthMHz: new(80), TxRateMbps: new(866.7),
			}},
			map[string]any{
				"interface":       "en0",
				"wireless":        true,
				"status":          "associated",
				"connected":       true,
				"ssid":            "lab",
				"channel":         float64(36),
				"frequency":       float64(5180),
				"signal":          float64(-60),
				"band":            "5GHz",
				"noiseDbm":        float64(-92),
				"snrDb":           float64(32),
				"channelWidthMhz": float64(80),
				"txRateMbps":      866.7,
			},
		},
		{
			"an unknown signal is left out",
			wifi.Observation{Status: wifi.StatusAssociated, Info: &wifi.Info{SSID: "lab", Channel: 44}},
			map[string]any{
				"interface": "en0", "wireless": true, "status": "associated", "connected": true,
				"ssid": "lab", "channel": float64(44),
			},
		},
		{
			"unknown omits any connection claim",
			wifi.Observation{Status: wifi.StatusUnknown, Cause: wifi.CauseServiceOff, Reason: "service off"},
			map[string]any{
				"interface": "en0", "wireless": true, "status": "unknown",
				"cause": "serviceOff", "reason": "service off",
			},
		},
		{
			"withheld omits any connection claim",
			wifi.Observation{
				Status:      wifi.StatusDetailsWithheld,
				Reason:      "location denied",
				Remediation: "check System Settings",
			},
			map[string]any{
				"interface":   "en0",
				"wireless":    true,
				"status":      "detailsWithheld",
				"reason":      "location denied",
				"remediation": "check System Settings",
				"withheldBy":  withheldBy,
			},
		},
		{
			"not associated",
			wifi.Observation{Status: wifi.StatusNotAssociated},
			map[string]any{"interface": "en0", "wireless": true, "status": "notAssociated", "connected": false},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			raw, err := json.Marshal(wiFiStateResponse("en0", tt.observation))
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			if decodeErr := json.Unmarshal(raw, &got); decodeErr != nil {
				t.Fatal(decodeErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("response = %s, want %+v", raw, tt.want)
			}
		})
	}
}
