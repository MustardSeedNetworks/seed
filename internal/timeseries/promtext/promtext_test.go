// SPDX-License-Identifier: BUSL-1.1

package promtext_test

import (
	"math"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/timeseries/promtext"
)

func TestWrite(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		families []promtext.Family
		want     string
	}{
		{
			name: "gauge with labels",
			families: []promtext.Family{{
				Name: "seed_probe_up", Help: "1 when the probe's last run succeeded.", Type: promtext.Gauge,
				Samples: []promtext.Sample{
					{
						Labels: []promtext.Label{{Name: "probe_id", Value: "dns-1"}, {Name: "kind", Value: "dns"}},
						Value:  1,
					},
					{
						Labels: []promtext.Label{{Name: "probe_id", Value: "ping-1"}, {Name: "kind", Value: "ping"}},
						Value:  0,
					},
				},
			}},
			want: "# HELP seed_probe_up 1 when the probe's last run succeeded.\n" +
				"# TYPE seed_probe_up gauge\n" +
				"seed_probe_up{probe_id=\"dns-1\",kind=\"dns\"} 1\n" +
				"seed_probe_up{probe_id=\"ping-1\",kind=\"ping\"} 0\n",
		},
		{
			// A device or interface name comes from the network: it must not
			// be able to close the label or start a new sample line.
			name: "hostile label value is escaped",
			families: []promtext.Family{{
				Name: "seed_target_up", Help: "h", Type: promtext.Gauge,
				Samples: []promtext.Sample{{
					Labels: []promtext.Label{{Name: "name", Value: "sw\"} 1\nseed_evil 1\\"}},
					Value:  1,
				}},
			}},
			want: "# HELP seed_target_up h\n# TYPE seed_target_up gauge\n" +
				"seed_target_up{name=\"sw\\\"} 1\\nseed_evil 1\\\\\"} 1\n",
		},
		{
			name: "help is escaped and special values spelled",
			families: []promtext.Family{
				{
					Name: "seed_x",
					Help: "a\\b\nc",
					Type: promtext.Counter,
					Samples: []promtext.Sample{
						{Value: math.Inf(1)},
						{Value: math.Inf(-1)},
						{Value: math.NaN()},
						{Value: 0.25},
					},
				},
			},
			want: "# HELP seed_x a\\\\b\\nc\n# TYPE seed_x counter\nseed_x +Inf\nseed_x -Inf\nseed_x NaN\nseed_x 0.25\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var b strings.Builder
			if err := promtext.Write(&b, tt.families); err != nil {
				t.Fatal(err)
			}
			if b.String() != tt.want {
				t.Errorf("got\n%s\nwant\n%s", b.String(), tt.want)
			}
		})
	}
}

func TestWriteRefusesInvalidNames(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		fam  promtext.Family
	}{
		{"metric name with a dash", promtext.Family{Name: "seed-x", Type: promtext.Gauge}},
		{"metric name starting with a digit", promtext.Family{Name: "1seed", Type: promtext.Gauge}},
		{"unknown type", promtext.Family{Name: "seed_x", Type: "summary"}},
		{"label name with a space", promtext.Family{Name: "seed_x", Type: promtext.Gauge, Samples: []promtext.Sample{
			{Labels: []promtext.Label{{Name: "a b", Value: "v"}}},
		}}},
		{"reserved label name", promtext.Family{Name: "seed_x", Type: promtext.Gauge, Samples: []promtext.Sample{
			{Labels: []promtext.Label{{Name: "__name__", Value: "v"}}},
		}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var b strings.Builder
			if err := promtext.Write(&b, []promtext.Family{tt.fam}); err == nil {
				t.Fatalf("wrote %q, want an error", b.String())
			}
			if b.Len() != 0 {
				t.Errorf("partial output %q", b.String())
			}
		})
	}
}
