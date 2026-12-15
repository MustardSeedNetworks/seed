//go:build linux

package wifi

import (
	"testing"

	"github.com/mdlayher/wifi"
)

func TestApplyStation(t *testing.T) {
	t.Parallel()
	info := &Info{}
	applyStation(info, &wifi.StationInfo{
		Signal:             -61,
		TransmitBitrate:    8667, // 866.7 Mbit/s in nl80211's 100 kbit/s units
		ReceiveBitrate:     0,
		TransmittedPackets: 4200,
		TransmitRetries:    0,
		TransmitFailed:     3,
	})

	if info.Signal != -61 {
		t.Errorf("Signal = %d, want -61", info.Signal)
	}
	if info.TxRateMbps == nil || *info.TxRateMbps != 866.7 {
		t.Errorf("TxRateMbps = %v, want 866.7", info.TxRateMbps)
	}
	if info.RxRateMbps != nil {
		t.Errorf("RxRateMbps = %v, want absent: nl80211 reports 0 when it has no rate", *info.RxRateMbps)
	}
	if info.TxPackets == nil || *info.TxPackets != 4200 ||
		info.TxRetries == nil || *info.TxRetries != 0 ||
		info.TxFailed == nil || *info.TxFailed != 3 {
		t.Errorf("counters = %v/%v/%v, want 4200/0/3", info.TxPackets, info.TxRetries, info.TxFailed)
	}
}

func TestLinkNoise(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		surveys []*wifi.SurveyInfo
		freq    int
		want    *int
	}{
		{
			name: "in-use entry wins over a frequency match",
			surveys: []*wifi.SurveyInfo{
				{Frequency: 5180, Noise: -90},
				{Frequency: 5200, Noise: -95, InUse: true},
			},
			freq: 5180,
			want: new(-95),
		},
		{
			name:    "frequency match when no entry is flagged",
			surveys: []*wifi.SurveyInfo{{Frequency: 2412, Noise: -80}, {Frequency: 2437, Noise: -93}},
			freq:    2437,
			want:    new(-93),
		},
		{
			name:    "unmeasured noise is absent",
			surveys: []*wifi.SurveyInfo{{Frequency: 2437, InUse: true}},
			freq:    2437,
		},
		{
			name:    "no entry for the channel",
			surveys: []*wifi.SurveyInfo{{Frequency: 2412, Noise: -80}},
			freq:    5180,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := linkNoise(tt.surveys, tt.freq)
			if (got == nil) != (tt.want == nil) || got != nil && *got != *tt.want {
				t.Fatalf("linkNoise = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestChannelWidthMHz(t *testing.T) {
	t.Parallel()
	tests := []struct {
		width wifi.ChannelWidth
		want  int
	}{
		{wifi.ChannelWidth20NoHT, 20},
		{wifi.ChannelWidth20, 20},
		{wifi.ChannelWidth40, 40},
		{wifi.ChannelWidth80, 80},
		{wifi.ChannelWidth80P80, 160},
		{wifi.ChannelWidth160, 160},
		{wifi.ChannelWidth320, 320},
		{wifi.ChannelWidth5, 0},
	}
	for _, tt := range tests {
		got := channelWidthMHz(tt.width)
		if tt.want == 0 {
			if got != nil {
				t.Errorf("channelWidthMHz(%v) = %d, want absent", tt.width, *got)
			}
			continue
		}
		if got == nil || *got != tt.want {
			t.Errorf("channelWidthMHz(%v) = %v, want %d", tt.width, got, tt.want)
		}
	}
}
