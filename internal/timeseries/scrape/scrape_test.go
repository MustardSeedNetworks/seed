// SPDX-License-Identifier: BUSL-1.1

package scrape_test

import (
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/polling"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/ifstats"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/promtext"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/scrape"
)

func render(t *testing.T, in scrape.Input) string {
	t.Helper()
	var b strings.Builder
	if err := promtext.Write(&b, scrape.Build(in)); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestBuild(t *testing.T) {
	t.Parallel()
	at := time.Unix(1_765_000_000, 0)
	up, down := true, false

	tests := []struct {
		name    string
		in      scrape.Input
		want    []string
		notWant []string
	}{
		{
			name: "probes: last run, success and latency; a probe that never ran has no sample",
			in: scrape.Input{Probes: []scrape.ProbeStatus{
				{ProbeID: "p1", Kind: "dns", Name: "Corp DNS", LastRun: at, Success: true, LatencyMs: 12.5},
				{ProbeID: "p2", Kind: "ping", Name: "Gateway", LastRun: at, Success: false},
				{ProbeID: "p3", Kind: "http", Name: "Never ran"},
			}},
			want: []string{
				`seed_probe_up{probe_id="p1",kind="dns",name="Corp DNS"} 1`,
				`seed_probe_up{probe_id="p2",kind="ping",name="Gateway"} 0`,
				`seed_probe_latency_seconds{probe_id="p1",kind="dns",name="Corp DNS"} 0.0125`,
				`seed_probe_last_run_timestamp_seconds{probe_id="p1",kind="dns",name="Corp DNS"} 1.765e+09`,
			},
			notWant: []string{`probe_id="p3"`, `seed_probe_latency_seconds{probe_id="p2"`},
		},
		{
			name: "polling targets: ok and partial are up, error is down, never polled is absent",
			in: scrape.Input{Targets: []*polling.Target{
				{ID: "t1", Name: "core-sw1", Enabled: true, LastStatus: "ok", LastPolledAt: at, LastSuccessAt: at},
				{ID: "t2", Name: "edge-rtr", Enabled: true, LastStatus: "error"},
				{ID: "t3", Name: "new", Enabled: true},
				{ID: "t4", Name: "disabled", Enabled: false, LastStatus: "ok"},
				{ID: "t5", Name: "udm", Enabled: true, LastStatus: polling.StatusPartial},
			}},
			want: []string{
				`seed_device_up{target_id="t1",name="core-sw1"} 1`,
				`seed_device_up{target_id="t5",name="udm"} 1`,
				`seed_device_up{target_id="t2",name="edge-rtr"} 0`,
				`seed_device_last_success_timestamp_seconds{target_id="t1",name="core-sw1"} 1.765e+09`,
				`seed_device_last_poll_timestamp_seconds{target_id="t1",name="core-sw1"} 1.765e+09`,
			},
			notWant: []string{`target_id="t3"`, `target_id="t4"`},
		},
		{
			name: "interfaces: oper state always, rates in bits once rated",
			in: scrape.Input{Interfaces: []ifstats.Interface{
				{
					TargetID:   "t1",
					TargetName: "core-sw1",
					IfIndex:    3,
					Name:       "Gi0/3",
					OperStatus: ifstats.OperUp,
					Rates: &ifstats.Rates{
						At:          at,
						InOctets:    new(float64(1000)),
						OutOctets:   new(float64(250)),
						InErrors:    0.5,
						OutDiscards: 2,
					},
				},
				{TargetID: "t1", TargetName: "core-sw1", IfIndex: 4, Name: "Gi0/4", OperStatus: ifstats.OperDown},
			}},
			want: []string{
				`seed_interface_oper_up{target_id="t1",device="core-sw1",if_index="3",interface="Gi0/3"} 1`,
				`seed_interface_oper_up{target_id="t1",device="core-sw1",if_index="4",interface="Gi0/4"} 0`,
				`seed_interface_receive_bits_per_second{target_id="t1",device="core-sw1",if_index="3",interface="Gi0/3"} 8000`,
				`seed_interface_transmit_bits_per_second{target_id="t1",device="core-sw1",if_index="3",interface="Gi0/3"} 2000`,
				`seed_interface_receive_errors_per_second{target_id="t1",device="core-sw1",if_index="3",interface="Gi0/3"} 0.5`,
				`seed_interface_transmit_discards_per_second{target_id="t1",device="core-sw1",if_index="3",interface="Gi0/3"} 2`,
				`seed_interface_rates_timestamp_seconds{target_id="t1",device="core-sw1",if_index="3",interface="Gi0/3"} 1.765e+09`,
			},
			notWant: []string{`seed_interface_receive_bits_per_second{target_id="t1",device="core-sw1",if_index="4"`},
		},
		{
			name: "open alerts: every severity and state has a sample, zero when absent",
			in: scrape.Input{OpenAlerts: []scrape.AlertCount{
				{Severity: "critical", Acknowledged: false, N: 2},
				{Severity: "warning", Acknowledged: true, N: 1},
			}},
			want: []string{
				`seed_alerts_open{severity="critical",state="active"} 2`,
				`seed_alerts_open{severity="warning",state="acknowledged"} 1`,
				`seed_alerts_open{severity="info",state="active"} 0`,
				`seed_alerts_open{severity="error",state="acknowledged"} 0`,
			},
		},
		{
			name: "link and discovery",
			in:   scrape.Input{LinkUp: &up, DiscoveredDevices: 42},
			want: []string{"seed_link_up 1", "seed_discovered_devices 42"},
		},
		{
			name:    "unknown link state has no sample",
			in:      scrape.Input{LinkUp: nil},
			notWant: []string{"\nseed_link_up "},
		},
		{
			name: "link down",
			in:   scrape.Input{LinkUp: &down},
			want: []string{"seed_link_up 0"},
		},
		{
			name: "a source that failed reports 0 and its families are empty",
			in:   scrape.Input{Failed: []string{scrape.SourceAlerts}},
			want: []string{
				`seed_scrape_source_up{source="alerts"} 0`,
				`seed_scrape_source_up{source="probes"} 1`,
			},
			notWant: []string{`seed_alerts_open{`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			out := render(t, tt.in)
			for _, w := range tt.want {
				if !strings.Contains(out, w+"\n") {
					t.Errorf("missing %q in\n%s", w, out)
				}
			}
			for _, nw := range tt.notWant {
				if strings.Contains(out, nw) {
					t.Errorf("unexpected %q in\n%s", nw, out)
				}
			}
		})
	}
}
