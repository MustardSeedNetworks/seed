package wifi_test

import (
	"math"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/wifi"
)

func TestInfoSNR(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		info   wifi.Info
		want   int
		wantOK bool
	}{
		{"noise reported", wifi.Info{SignalDBm: new(-60), NoiseDBm: new(-92)}, 32, true},
		{"no noise floor is not an SNR of 0", wifi.Info{SignalDBm: new(-60)}, 0, false},
		{"nor is an unknown signal", wifi.Info{NoiseDBm: new(-92)}, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := tt.info.SNR()
			if got != tt.want || ok != tt.wantOK {
				t.Fatalf("SNR() = %d, %t; want %d, %t", got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestInfoBand(t *testing.T) {
	t.Parallel()
	tests := []struct {
		freq int
		want string
	}{
		{2437, wifi.Band24GHz},
		{5220, wifi.Band5GHz},
		{6115, wifi.Band6GHz},
		{0, ""},
	}
	for _, tt := range tests {
		info := wifi.Info{Frequency: tt.freq}
		if got := info.Band(); got != tt.want {
			t.Errorf("Band() at %d MHz = %q, want %q", tt.freq, got, tt.want)
		}
	}
}

func TestTxRetryShare(t *testing.T) {
	t.Parallel()
	read := func(bssid string, packets, retries uint64) *wifi.Info {
		return &wifi.Info{BSSID: bssid, TxPackets: new(packets), TxRetries: new(retries)}
	}
	tests := []struct {
		name          string
		before, after *wifi.Info
		want          float64
		wantOK        bool
	}{
		{"share of attempts", read("ap", 1000, 50), read("ap", 1300, 150), 0.25, true},
		{"clean window", read("ap", 10, 0), read("ap", 20, 0), 0, true},
		{"nothing sent", read("ap", 10, 2), read("ap", 10, 2), 0, false},
		{"counter reset", read("ap", 900, 40), read("ap", 100, 5), 0, false},
		{"retries went backwards", read("ap", 100, 40), read("ap", 200, 5), 0, false},
		{"roamed between reads", read("ap1", 100, 0), read("ap2", 200, 10), 0, false},
		{"no counters", &wifi.Info{BSSID: "ap"}, &wifi.Info{BSSID: "ap"}, 0, false},
		{"missing read", nil, read("ap", 1, 1), 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := wifi.TxRetryShare(tt.before, tt.after)
			if ok != tt.wantOK || math.Abs(got-tt.want) > 1e-9 {
				t.Fatalf("TxRetryShare = %v, %t; want %v, %t", got, ok, tt.want, tt.wantOK)
			}
		})
	}
}
