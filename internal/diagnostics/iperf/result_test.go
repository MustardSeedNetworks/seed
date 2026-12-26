package iperf_test

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/iperf"
)

// The files are the summaries iperf3 3.22 printed for real runs, so each figure is held
// against the direction it belongs to and against what arrived, not what was sent.
func TestParseClientResultOfRealRuns(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		file, protocol, direction string
		want                      iperf.Result // rates rounded to whole Mbps, the loss to 0.1 %
	}{
		"TCP, both directions": {
			file: "tcp-both", protocol: "tcp", direction: "bidirectional",
			want: iperf.Result{
				Bandwidth: 7614, DownloadBandwidth: 7614, UploadBandwidth: 7107,
				Transfer: 1993, DownloadTransfer: 1993, UploadTransfer: 1860, Retransmits: 18, Duration: 2.1,
			},
		},
		"UDP upload": {
			file: "udp-upload", protocol: "udp", direction: "upload",
			want: iperf.Result{Bandwidth: 770, Transfer: 193, LostPackets: 52213, LostPercent: 81.5, Jitter: 0.1, Duration: 2},
		},
		"UDP download": {
			file: "udp-download", protocol: "udp", direction: "download",
			want: iperf.Result{Bandwidth: 686, Transfer: 172, LostPackets: 56732, LostPercent: 84.4, Jitter: 0.1, Duration: 2},
		},
		"UDP, both directions": {
			file: "udp-both", protocol: "udp", direction: "bidirectional",
			want: iperf.Result{
				Bandwidth: 171, DownloadBandwidth: 171, UploadBandwidth: 170,
				Transfer: 43, DownloadTransfer: 43, UploadTransfer: 43,
				LostPackets: 908, LostPercent: 14.8, Jitter: 0.1, Duration: 2,
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			output, err := os.ReadFile(filepath.Join("testdata", "results", tc.file+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var parsed iperf.IperfJSON
			if err = json.Unmarshal(output, &parsed); err != nil {
				t.Fatal(err)
			}

			got := iperf.ParseClientResult(&parsed, &iperf.ClientConfig{Protocol: tc.protocol}, tc.direction)

			for _, figure := range []struct {
				name      string
				got, want float64
				unit      float64
			}{
				{"bandwidth", got.Bandwidth, tc.want.Bandwidth, 1},
				{"download", got.DownloadBandwidth, tc.want.DownloadBandwidth, 1},
				{"upload", got.UploadBandwidth, tc.want.UploadBandwidth, 1},
				{"bits per second", got.BitsPerSecond / 1e6, tc.want.Bandwidth, 1},
				{"transfer", got.Transfer, tc.want.Transfer, 1},
				{"download transfer", got.DownloadTransfer, tc.want.DownloadTransfer, 1},
				{"upload transfer", got.UploadTransfer, tc.want.UploadTransfer, 1},
				{"loss", got.LostPercent, tc.want.LostPercent, 0.1},
				{"jitter", got.Jitter, tc.want.Jitter, 0.1},
				{"duration", got.Duration, tc.want.Duration, 0.1},
				{"lost packets", float64(got.LostPackets), float64(tc.want.LostPackets), 1},
				{"retransmits", float64(got.Retransmits), float64(tc.want.Retransmits), 1},
			} {
				if math.Abs(figure.got-figure.want) > figure.unit/2 {
					t.Errorf("%s = %v, want %v", figure.name, figure.got, figure.want)
				}
			}
		})
	}
}
