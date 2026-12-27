package autotest_test

import (
	"errors"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/autotest"
	"github.com/MustardSeedNetworks/seed/internal/wifi"
)

const (
	freq24 = 2437
	freq5  = 5180
)

func joined(signal, freq int, noise *int) wifi.Observation {
	return wifi.Observation{Status: wifi.StatusAssociated, Info: &wifi.Info{
		SSID: "corp", BSSID: "aa:aa:aa:aa:aa:01", SignalDBm: &signal, Frequency: freq, NoiseDBm: noise,
	}}
}

// bss is another BSS of the joined network, on 5 GHz.
func bss(bssid string, signal int) *wifi.ScannedNetwork {
	return &wifi.ScannedNetwork{SSID: "corp", BSSID: bssid, Signal: signal, Frequency: freq5}
}

func wifiLink(obs wifi.Observation, nets []*wifi.ScannedNetwork, scanErr error) autotest.WiFiLink {
	return autotest.WiFiLink{
		Wireless: func(iface string) bool { return iface == "eth0" },
		Observe:  func(string) wifi.Observation { return obs },
		Scan:     func(string) ([]*wifi.ScannedNetwork, error) { return nets, scanErr },
		Thresholds: func() autotest.WiFiThresholds {
			return autotest.WiFiThresholds{Warning: -70, Critical: -80}
		},
	}
}

func TestWiFiStage(t *testing.T) {
	t.Parallel()

	noise := func(n int) *int { return &n }
	tests := []struct {
		name    string
		link    autotest.WiFiLink
		outcome autotest.Outcome
		reason  autotest.Reason
	}{
		{
			"wired interface",
			autotest.WiFiLink{Wireless: func(string) bool { return false }},
			autotest.OutcomeSkipped, autotest.ReasonWired,
		},
		{
			"not associated", wifiLink(wifi.Observation{Status: wifi.StatusNotAssociated}, nil, nil),
			autotest.OutcomeFail, autotest.ReasonNotAssociated,
		},
		{
			"details withheld", wifiLink(wifi.Observation{Status: wifi.StatusDetailsWithheld}, nil, nil),
			autotest.OutcomeUnknown, autotest.ReasonWithheld,
		},
		{
			"the system could not be asked", wifiLink(wifi.Observation{Status: wifi.StatusUnknown}, nil, nil),
			autotest.OutcomeUnknown, autotest.ReasonError,
		},
		{
			"a signal nobody measured is not judged",
			wifiLink(wifi.Observation{Status: wifi.StatusAssociated, Info: &wifi.Info{SSID: "corp", Frequency: freq5}},
				[]*wifi.ScannedNetwork{bss("aa:aa:aa:aa:aa:02", -50)}, nil),
			autotest.OutcomeUnknown, autotest.ReasonSignalUnknown,
		},
		{
			"strong link", wifiLink(joined(-55, freq5, noise(-95)), nil, nil),
			autotest.OutcomePass, autotest.ReasonOK,
		},
		{
			"no noise floor is not judged", wifiLink(joined(-55, freq5, nil), nil, nil),
			autotest.OutcomePass, autotest.ReasonOK,
		},
		{
			"signal at the warning threshold", wifiLink(joined(-70, freq5, noise(-100)), nil, nil),
			autotest.OutcomeWarn, autotest.ReasonWeakSignal,
		},
		{
			"signal at the critical threshold", wifiLink(joined(-80, freq5, noise(-100)), nil, nil),
			autotest.OutcomeFail, autotest.ReasonWeakSignal,
		},
		{
			"low SNR", wifiLink(joined(-65, freq5, noise(-85)), nil, nil),
			autotest.OutcomeWarn, autotest.ReasonLowSNR,
		},
		{
			"very low SNR outranks a weak-signal warning", wifiLink(joined(-72, freq5, noise(-80)), nil, nil),
			autotest.OutcomeFail, autotest.ReasonLowSNR,
		},
		{
			"stronger BSS of the network", wifiLink(joined(-62, freq5, nil),
				[]*wifi.ScannedNetwork{bss("aa:aa:aa:aa:aa:02", -50)}, nil),
			autotest.OutcomeWarn, autotest.ReasonStrongerBSS,
		},
		{
			"stronger BSS of another network",
			wifiLink(
				joined(-62, freq5, nil),
				[]*wifi.ScannedNetwork{
					{SSID: "guest", BSSID: "bb:bb:bb:bb:bb:01", Signal: -40, Frequency: freq5},
				},
				nil,
			),
			autotest.OutcomePass,
			autotest.ReasonOK,
		},
		{
			"the joined BSS in the scan", wifiLink(joined(-62, freq5, nil),
				[]*wifi.ScannedNetwork{bss("aa:aa:aa:aa:aa:01", -40)}, nil),
			autotest.OutcomePass, autotest.ReasonOK,
		},
		{
			"the joined BSS in the scan, upper case", wifiLink(joined(-62, freq5, nil),
				[]*wifi.ScannedNetwork{bss("AA:AA:AA:AA:AA:01", -40)}, nil),
			autotest.OutcomePass, autotest.ReasonOK,
		},
		{
			"a hidden network has no name to match", wifiLink(wifi.Observation{
				Status: wifi.StatusAssociated,
				Info:   &wifi.Info{BSSID: "aa:aa:aa:aa:aa:01", SignalDBm: new(-62), Frequency: freq5},
			},
				[]*wifi.ScannedNetwork{{BSSID: "cc:cc:cc:cc:cc:01", Signal: -40, Frequency: freq5}}, nil),
			autotest.OutcomePass, autotest.ReasonOK,
		},
		{
			"5 GHz of the network in reach from 2.4 GHz", wifiLink(joined(-58, freq24, nil),
				[]*wifi.ScannedNetwork{bss("aa:aa:aa:aa:aa:02", -64)}, nil),
			autotest.OutcomeWarn, autotest.ReasonSlowerBand,
		},
		{
			"5 GHz of the network too weak to use", wifiLink(joined(-58, freq24, nil),
				[]*wifi.ScannedNetwork{bss("aa:aa:aa:aa:aa:02", -75)}, nil),
			autotest.OutcomePass, autotest.ReasonOK,
		},
		{
			"a failed scan keeps the link's grade", wifiLink(joined(-55, freq5, nil), nil, errors.New("scanner down")),
			autotest.OutcomePass, autotest.ReasonOK,
		},
		{
			"a weak link is not re-graded by the scan", wifiLink(joined(-75, freq5, nil),
				[]*wifi.ScannedNetwork{bss("aa:aa:aa:aa:aa:02", -60)}, nil),
			autotest.OutcomeWarn, autotest.ReasonWeakSignal,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			check(t, runOne(t, autotest.WiFiStage(tc.link), autotest.Spec{}), tc.outcome, tc.reason)
		})
	}
}

func TestWiFiStageReadings(t *testing.T) {
	t.Parallel()

	noise := -92
	got := runOne(t, autotest.WiFiStage(wifiLink(joined(-60, freq5, &noise), nil, errors.New("scanner down"))),
		autotest.Spec{})
	want := map[string]string{
		"ssid": "corp", "bssid": "aa:aa:aa:aa:aa:01", "signal": "-60 dBm", "snr": "32 dB", "band": wifi.Band5GHz,
	}
	if len(got.Readings) != len(want) {
		t.Fatalf("readings %+v, want %v", got.Readings, want)
	}
	for _, r := range got.Readings {
		if want[r.Label] != r.Value {
			t.Errorf("reading %s = %q, want %q", r.Label, r.Value, want[r.Label])
		}
	}
	if got.Message != "scanner down" {
		t.Errorf("message %q, want the scan error", got.Message)
	}
}
