package orchestrator_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/polling/observation"
	snmpanomaly "github.com/MustardSeedNetworks/seed/internal/polling/snmp/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/fdb"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/hostresources"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/iftable"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/lldp"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/poe"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/routing"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/stp"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/sysinfo"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/orchestrator"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/sink"
)

// observationLog is the sink's store: it keeps the kind of every observation
// the recorder hands on.
type observationLog struct{ kinds []string }

func (l *observationLog) Insert(_ context.Context, obs *observation.SNMPObservation) error {
	l.kinds = append(l.kinds, obs.Kind)
	return nil
}

func newRowRecorder(poller string) (*rowRecorder, *observationLog) {
	log := &observationLog{}
	return &rowRecorder{poller: poller, next: sink.New(log, slog.New(slog.DiscardHandler), nil)}, log
}

// NIAC keys its manifest's expectedObservations by these names (its
// internal/scenario Collector* constants). Neither repository imports the
// other, so a rename here without one there silently unpairs them. stp and
// ip_sla are the ones NIAC's manifest does not count yet; a manifest from
// before NIAC counted poe has no poe key, which promises nothing.
func TestCollectorsAreTheNamesNIACKeysBy(t *testing.T) {
	t.Parallel()
	var names []string
	for _, collector := range orchestrator.Collectors(nopClientFactory, &rowRecorder{}, at) {
		names = append(names, collector.Name())
	}
	want := []string{
		"sys_info", "if_table", "lldp", "cdp", "fdp", "arp", "fdb", "routing", "host_resources", "bgp4_mib", "stp",
		"ip_sla", "poe",
	}
	if !slices.Equal(names, want) {
		t.Fatalf("collectors = %v, want %v", names, want)
	}
}

func TestRowRecorderCountsFDBPortsNotMACs(t *testing.T) {
	t.Parallel()
	recorder, _ := newRowRecorder("")
	err := recorder.PublishFDB(context.Background(), fdb.Observation{Entries: []fdb.Entry{
		{MACAddress: "00:00:5e:00:53:01", BridgePort: 1},
		{MACAddress: "00:00:5e:00:53:02", BridgePort: 1},
		{MACAddress: "00:00:5e:00:53:03", BridgePort: 2},
	}})
	if err != nil {
		t.Fatalf("PublishFDB: %v", err)
	}
	if recorder.rows != 2 {
		t.Fatalf("rows = %d, want 2 bridge ports", recorder.rows)
	}
}

func TestRowRecorderLeavesOutThePollersFDBEntry(t *testing.T) {
	t.Parallel()
	recorder, _ := newRowRecorder("00:00:5e:00:53:ff")
	err := recorder.PublishFDB(context.Background(), fdb.Observation{Entries: []fdb.Entry{
		{MACAddress: "00:00:5e:00:53:01", BridgePort: 1},
		{MACAddress: "00:00:5e:00:53:ff", BridgePort: 43},
	}})
	if err != nil {
		t.Fatalf("PublishFDB: %v", err)
	}
	if recorder.rows != 1 {
		t.Fatalf("rows = %d, want 1 (the poller's own port is not the pack's)", recorder.rows)
	}
}

// The topology consumers read what the sink stored, so a count the recorder
// keeps for itself would leave them nothing to reconcile.
func TestRowRecorderHandsEveryObservationToTheSink(t *testing.T) {
	t.Parallel()
	recorder, log := newRowRecorder("")
	ctx := context.Background()
	if err := recorder.PublishLLDP(ctx, lldp.Observation{Neighbors: []lldp.Neighbor{{SysName: "sw2"}}}); err != nil {
		t.Fatalf("PublishLLDP: %v", err)
	}
	if err := recorder.PublishFDB(ctx, fdb.Observation{}); err != nil {
		t.Fatalf("PublishFDB: %v", err)
	}
	if want := []string{sink.KindLLDP, sink.KindFDB}; !slices.Equal(log.kinds, want) {
		t.Fatalf("stored kinds = %q, want %q", log.kinds, want)
	}
}

func TestTallyResults(t *testing.T) {
	t.Parallel()
	tallies := tallyResults([]packResult{
		{Collector: "lldp", Agent: "sw1", Rows: 3},
		{Collector: "lldp", Agent: "sw2", Rows: 2},
		{Collector: "lldp", Agent: "host", Rows: 0},
		{Collector: "routing", Agent: "sw1", Err: errors.New("timeout")},
	})
	if got := tallies["lldp"]; got.Devices != 2 || got.Rows != 5 || len(got.Errors) != 0 {
		t.Errorf("lldp = %+v, want 2 devices, 5 rows, no errors (an empty table is not a device)", got)
	}
	if got := tallies["routing"]; got.Devices != 0 || len(got.Errors) != 1 || got.Errors[0] != "sw1: timeout" {
		t.Errorf("routing = %+v, want one error naming sw1 and no devices", got)
	}
}

func TestPackFindings(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		expected map[string]packObservation
		tallies  map[string]packTally
		want     []string
	}{
		{
			name:     "matching counts",
			expected: map[string]packObservation{"if_table": {Devices: 2, Rows: 7}, "lldp": {Devices: 2}},
			tallies:  map[string]packTally{"if_table": {Devices: 2, Rows: 7}, "lldp": {Devices: 2, Rows: 9}},
		},
		{
			name:     "device count differs",
			expected: map[string]packObservation{"lldp": {Devices: 3}},
			tallies:  map[string]packTally{"lldp": {Devices: 2, Rows: 4}},
			want:     []string{"lldp: found rows on 2 devices, the manifest promises 3"},
		},
		{
			name:     "row count differs",
			expected: map[string]packObservation{"routing": {Devices: 1, Rows: 2}},
			tallies:  map[string]packTally{"routing": {Devices: 1, Rows: 5}},
			want:     []string{"routing: found 5 rows, the manifest promises 2"},
		},
		{
			name:     "promised collector found nothing",
			expected: map[string]packObservation{"fdb": {Devices: 1, Rows: 3}},
			want: []string{
				"fdb: found rows on 0 devices, the manifest promises 1",
				"fdb: found 0 rows, the manifest promises 3",
			},
		},
		{
			name:    "unpromised collector finding rows is no finding",
			tallies: map[string]packTally{"bgp4_mib": {Devices: 1, Rows: 2}},
		},
		{
			name:    "unpromised collector erroring is a finding",
			tallies: map[string]packTally{"bgp4_mib": {Errors: []string{"r1: timeout"}}},
			want:    []string{"bgp4_mib: collect failed on r1: timeout"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := packFindings(tt.expected, tt.tallies); !slices.Equal(got, tt.want) {
				t.Errorf("findings = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAgentRows(t *testing.T) {
	t.Parallel()
	got := agentRows([]packResult{
		{Collector: "sys_info", Agent: "sw2", Rows: 1},
		{Collector: "sys_info", Agent: "sw1", Rows: 1},
		{Collector: "lldp", Agent: "sw1", Err: errors.New("timeout")},
	})
	want := []string{"sw1: sys_info=1 lldp=error", "sw2: sys_info=1"}
	if !slices.Equal(got, want) {
		t.Errorf("agentRows = %q, want %q", got, want)
	}
}

func TestTopologyFindings(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name            string
		authored, drawn []packLink
		want            []string
	}{
		{
			name:     "the same pairs in either order",
			authored: []packLink{{"core", "acc1"}, {"acc1", "pump"}},
			drawn:    []packLink{{"pump", "acc1"}, {"acc1", "core"}},
		},
		{
			name:     "parallel cables are one pair",
			authored: []packLink{{"core", "dist"}, {"dist", "core"}},
			drawn:    []packLink{{"core", "dist"}},
		},
		{
			name:     "a cable left out",
			authored: []packLink{{"core", "acc1"}, {"acc1", "pump"}},
			drawn:    []packLink{{"acc1", "core"}},
			want:     []string{"topology: no link drawn for authored acc1 -- pump"},
		},
		{
			name:     "a cable invented",
			authored: []packLink{{"core", "acc1"}},
			drawn:    []packLink{{"acc1", "core"}, {"core", "pump"}},
			want:     []string{"topology: link drawn for core -- pump, which the pack does not author"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := topologyFindings(tt.authored, tt.drawn); !slices.Equal(got, tt.want) {
				t.Errorf("findings = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAlertFindings(t *testing.T) {
	t.Parallel()
	fault := packFault{Device: "core", Interface: "Gi0/2"}
	down := func(source, iface string) *alerts.Alert {
		return &alerts.Alert{Rule: ifaceDownRule, Source: source, Title: "Interface " + iface + " down on " + source}
	}
	noDown := "alerts: no iface.down for core Gi0/2, which NIAC took down"
	tests := []struct {
		name   string
		raised []*alerts.Alert
		want   []string
	}{
		{name: "the fault once", raised: []*alerts.Alert{down("core", "Gi0/2")}},
		{name: "nothing raised", want: []string{noDown}},
		{
			name:   "an interface whose name extends the faulted one",
			raised: []*alerts.Alert{down("core", "Gi0/20")},
			want: []string{
				`alerts: iface.down on core ("Interface Gi0/20 down on core"), which the faults do not explain`,
				noDown,
			},
		},
		{
			name:   "the same interface on another device",
			raised: []*alerts.Alert{down("core", "Gi0/2"), down("dist", "Gi0/2")},
			want: []string{
				`alerts: iface.down on dist ("Interface Gi0/2 down on dist"), which the faults do not explain`,
			},
		},
		{
			name: "another rule on the faulted device",
			raised: []*alerts.Alert{
				down("core", "Gi0/2"),
				{Rule: alerts.RuleSTPRootChange, Source: "core", Title: "Spanning-tree root bridge changed on core"},
			},
			want: []string{
				`alerts: stp.root_change on core ("Spanning-tree root bridge changed on core"), ` +
					"which the faults do not explain",
			},
		},
		{
			name:   "raised twice",
			raised: []*alerts.Alert{down("core", "Gi0/2"), down("core", "Gi0/2")},
			want:   []string{"alerts: 2 iface.down alerts for core Gi0/2, want one"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := alertFindings(fault, tt.raised); !slices.Equal(got, tt.want) {
				t.Errorf("findings = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestResourceAlertFindings(t *testing.T) {
	t.Parallel()
	targets := resourceTargets{Device: "app01", MemoryIndex: 10, DiskIndex: 20, Prefix: "10.0.0.0/24"}
	withdrawn := func(source string, prefixes ...string) *alerts.Alert {
		routes := make([]alerts.RouteWithdrawal, 0, len(prefixes))
		for _, prefix := range prefixes {
			routes = append(routes, alerts.RouteWithdrawal{Prefix: prefix})
		}
		evidence, err := json.Marshal(alerts.RouteWithdrawnEvidence{Withdrawn: len(routes), Routes: routes})
		if err != nil {
			t.Fatal(err)
		}
		return &alerts.Alert{
			Rule: alerts.RuleRouteWithdrawn, Source: source, Title: "route(s) withdrawn", Metadata: string(evidence),
		}
	}
	mask := withdrawn("app01", "10.0.0.0/24")
	noMask := "alerts: no route.withdrawn for app01 10.0.0.0/24, which NIAC faulted with bad_mask"
	tests := []struct {
		name   string
		raised []*alerts.Alert
		want   []string
	}{
		{name: "the fault once", raised: []*alerts.Alert{mask}},
		{
			name:   "the faulted prefix among others",
			raised: []*alerts.Alert{withdrawn("app01", "10.9.0.0/16", "10.0.0.0/24")},
		},
		{
			name:   "another route withdrawn",
			raised: []*alerts.Alert{withdrawn("app01", "10.9.0.0/16")},
			want: []string{
				`alerts: route.withdrawn on app01 ("route(s) withdrawn"), which the faults do not explain`,
				noMask,
			},
		},
		{name: "nothing raised", want: []string{noMask}},
		{
			name:   "the healthy control withdraws the prefix",
			raised: []*alerts.Alert{mask, withdrawn("app02", "10.0.0.0/24")},
			want: []string{
				`alerts: route.withdrawn on app02 ("route(s) withdrawn"), which the faults do not explain`,
			},
		},
		{
			name:   "another rule on the faulted device",
			raised: []*alerts.Alert{mask, {Rule: alerts.RuleBGPFlap, Source: "app01", Title: "r"}},
			want:   []string{`alerts: bgp.flap on app01 ("r"), which the faults do not explain`},
		},
		{
			name:   "raised twice",
			raised: []*alerts.Alert{mask, mask},
			want:   []string{"alerts: 2 route.withdrawn alerts for app01 10.0.0.0/24, want one"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := resourceAlertFindings(targets, tt.raised); !slices.Equal(got, tt.want) {
				t.Errorf("findings = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestClearFindings(t *testing.T) {
	t.Parallel()
	healthy := func() hostSnapshot {
		return hostSnapshot{
			Used: map[uint32]uint64{10: 25, 20: 25}, Load: map[uint32]int{1: 18}, Prefixes: []string{"10.0.0.0/24"},
		}
	}
	baseline := map[string]hostSnapshot{"app01": healthy(), "app02": healthy()}
	stillFull := healthy()
	stillFull.Used[20] = 99
	stillLoaded := healthy()
	stillLoaded.Load[1] = 95
	stillMasked := healthy()
	stillMasked.Prefixes = []string{"10.0.0.0/16", "10.0.0.0/24"}
	tests := []struct {
		name    string
		cleared map[string]hostSnapshot
		want    []string
	}{
		{name: "back at baseline", cleared: map[string]hostSnapshot{"app01": healthy(), "app02": healthy()}},
		{
			name:    "the disk stays full",
			cleared: map[string]hostSnapshot{"app01": stillFull, "app02": healthy()},
			want: []string{
				"clear: app01 reads used map[10:25 20:99], load map[1:18], routes [10.0.0.0/24] once the faults " +
					"cleared, baseline used map[10:25 20:25], load map[1:18], routes [10.0.0.0/24]",
			},
		},
		{
			name:    "the processors stay loaded",
			cleared: map[string]hostSnapshot{"app01": stillLoaded, "app02": healthy()},
			want: []string{
				"clear: app01 reads used map[10:25 20:25], load map[1:95], routes [10.0.0.0/24] once the faults " +
					"cleared, baseline used map[10:25 20:25], load map[1:18], routes [10.0.0.0/24]",
			},
		},
		{
			name:    "the faulted route stays",
			cleared: map[string]hostSnapshot{"app01": stillMasked, "app02": healthy()},
			want: []string{
				"clear: app01 reads used map[10:25 20:25], load map[1:18], routes [10.0.0.0/16 10.0.0.0/24] once " +
					"the faults cleared, baseline used map[10:25 20:25], load map[1:18], routes [10.0.0.0/24]",
			},
		},
		{
			name:    "an agent not read",
			cleared: map[string]hostSnapshot{"app02": healthy()},
			want:    []string{"clear: no host_resources or routing read from app01"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := clearFindings(baseline, tt.cleared); !slices.Equal(got, tt.want) {
				t.Errorf("findings = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestHostRecorderSnapshotsAndHandsOn(t *testing.T) {
	t.Parallel()
	log := &observationLog{}
	recorder := newHostRecorder(sink.New(log, slog.New(slog.DiscardHandler), nil))
	if err := recorder.PublishHostResources(context.Background(), hostresources.Observation{
		TargetID:   "app01",
		Storage:    []hostresources.Storage{{Index: 10, UsedBytes: 4096}, {Index: 20, UsedBytes: 8192}},
		Processors: []hostresources.Processor{{Index: 1, LoadPct: 95}},
	}); err != nil {
		t.Fatalf("PublishHostResources: %v", err)
	}
	routes := []routing.Route{
		{Destination: "10.0.0.0", Mask: "255.255.255.0", NextHop: "0.0.0.0"},
		{Destination: "0.0.0.0", Mask: "0.0.0.0", NextHop: "10.0.0.1"},
		{Destination: "10.0.0.0", Mask: "255.255.255.0", NextHop: "10.0.0.2"},
		{Destination: "10.1.0.0", Mask: "255.0.255.0", NextHop: "10.0.0.1"},
	}
	routed := routing.Observation{TargetID: "app01", Routes: routes}
	if err := recorder.PublishRouting(context.Background(), routed); err != nil {
		t.Fatalf("PublishRouting: %v", err)
	}
	want := hostSnapshot{
		Used: map[uint32]uint64{10: 4096, 20: 8192}, Load: map[uint32]int{1: 95},
		Prefixes: []string{"0.0.0.0/0", "10.0.0.0/24", "10.1.0.0/255.0.255.0"},
	}
	got := recorder.take()
	if len(got) != 1 || !got["app01"].equal(want) {
		t.Errorf("snapshots = %v, want app01: %s", got, want)
	}
	if again := recorder.take(); len(again) != 0 {
		t.Errorf("a second take = %v, want none", again)
	}
	if !slices.Equal(log.kinds, []string{"host_resources", "routing"}) {
		t.Errorf("handed on %v, want host_resources then routing", log.kinds)
	}
}

func TestDetectionFindings(t *testing.T) {
	t.Parallel()
	targets := resourceTargets{Device: "app01", Interface: "eth0", MemoryIndex: 10, DiskIndex: 20}
	detection := func(def, subject string) anomaly.Detection {
		return anomaly.Detection{
			DefKey: def, Subject: anomaly.SubjectRef{ID: subject},
			Evidence: map[string]string{snmpanomaly.EvidenceFinding: def + " on " + subject},
		}
	}
	all := []anomaly.Detection{
		detection(snmpanomaly.DefHighMemory, "app01/storage/10"),
		detection(snmpanomaly.DefHighDisk, "app01/storage/20"),
		detection(snmpanomaly.DefHighCPU, "app01"),
		detection(snmpanomaly.DefFCSErrors, "app01/eth0"),
		detection(snmpanomaly.DefHighUtilization, "app01/eth0"),
	}
	tests := []struct {
		name string
		want []expectedDetection
		got  []anomaly.Detection
		find []string
	}{
		{name: "every fault detected", want: targets.phaseDetections(), got: all},
		{
			name: "seen twice across the phase's polls",
			want: targets.phaseDetections(), got: append(slices.Clone(all), all[3]),
		},
		{
			name: "one fault missed",
			want: targets.phaseDetections(), got: all[:4],
			find: []string{
				"anomalies: no snmp-high-utilization for app01/eth0, which NIAC faulted with high_utilization",
			},
		},
		{
			name: "the healthy control detected",
			want: targets.phaseDetections(),
			got:  append(slices.Clone(all), detection(snmpanomaly.DefHighCPU, "app02")),
			find: []string{
				`anomalies: snmp-high-cpu on app02 ("snmp-high-cpu on app02"), which the faults do not explain`,
			},
		},
		{name: "a quiet poll", got: nil},
		{
			name: "anything after the clear",
			got:  []anomaly.Detection{detection(snmpanomaly.DefFCSErrors, "app01/eth0")},
			find: []string{
				`anomalies: snmp-fcs-errors on app01/eth0 ("snmp-fcs-errors on app01/eth0"), ` +
					"which the faults do not explain",
			},
		},
		{
			name: "the reboot",
			want: targets.rebootDetections(),
			got:  []anomaly.Detection{detection(snmpanomaly.DefDeviceRebooted, "app01")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := detectionFindings(tt.want, tt.got); !slices.Equal(got, tt.find) {
				t.Errorf("findings = %q, want %q", got, tt.find)
			}
		})
	}
	// While counters from the faults still rate, a poll may detect them, but
	// need not.
	if got := unexplainedDetections(targets.phaseDetections(), all[3:4]); len(got) != 0 {
		t.Errorf("clearing findings = %q, want none", got)
	}
}

func TestPackDetections(t *testing.T) {
	t.Parallel()
	got := packDetections(packSTPChange{Device: "core"}, []packFinding{
		{Device: "acc1", Interface: "Hu1/0/49", Type: "packet_discards", Value: 9},
		{Device: "acc2", Interface: "Hu1/0/49", Type: "fcs_errors", Value: 12},
		{Device: "acc3", Interface: "Hu1/0/49", Type: "interface_errors", Value: 4},
		{Device: "acc4", Interface: "Hu1/0/49", Type: "high_utilization", Value: 88},
		{Device: "acc4", Interface: "Hu1/0/50", Type: "high_utilization", Value: 79},
		{Device: "PLT-ACC-SW01", Interface: "GigabitEthernet1/0/10", Type: "half_duplex"},
		{Device: "ap-sw", Interface: "Te1/0/1", Type: "poe_loss"},
	})
	want := []expectedDetection{
		{snmpanomaly.DefSTPTopologyChange, "core", "signalled a topology change on"},
		{snmpanomaly.DefPacketDiscards, "acc1/Hu1/0/49", "authors packet_discards on"},
		{snmpanomaly.DefFCSErrors, "acc2/Hu1/0/49", "authors fcs_errors on"},
		{snmpanomaly.DefInterfaceErrors, "acc3/Hu1/0/49", "authors interface_errors on"},
		{snmpanomaly.DefHighUtilization, "acc4/Hu1/0/49", "authors high_utilization on"},
		{snmpanomaly.DefHalfDuplex, "PLT-ACC-SW01/GigabitEthernet1/0/10", "authors half_duplex on"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("detections = %v, want %v", got, want)
	}
}

func TestFirstPollDetections(t *testing.T) {
	t.Parallel()
	got := firstPollDetections([]packFinding{
		{Device: "acc2", Interface: "Hu1/0/49", Type: "fcs_errors", Value: 12},
		{Device: "PLT-ACC-SW01", Interface: "GigabitEthernet1/0/10", Type: "half_duplex"},
		{Device: "ap-sw", Interface: "Te1/0/1", Type: "poe_loss"},
	})
	want := []expectedDetection{
		{snmpanomaly.DefHalfDuplex, "PLT-ACC-SW01/GigabitEthernet1/0/10", "authors half_duplex on"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("detections = %v, want %v", got, want)
	}
	if none := firstPollDetections(nil); len(none) != 0 {
		t.Errorf("detections = %v, want none", none)
	}
}

func TestUnexplainedAlerts(t *testing.T) {
	t.Parallel()
	got := unexplainedAlerts([]*alerts.Alert{{Rule: "iface.down", Source: "app01", Title: "t"}})
	if want := []string{`alerts: iface.down on app01 ("t"), which no active fault explains`}; !slices.Equal(got, want) {
		t.Errorf("findings = %q, want %q", got, want)
	}
	if quiet := unexplainedAlerts(nil); len(quiet) != 0 {
		t.Errorf("findings = %q, want none", quiet)
	}
}

func TestDetectingPublisherRunsTheRules(t *testing.T) {
	t.Parallel()
	log := &observationLog{}
	p := newDetectingPublisher(sink.New(log, slog.New(slog.DiscardHandler), nil))
	ctx := context.Background()
	for _, ticks := range []uint32{500_000, 300} {
		if err := p.PublishSysInfo(ctx, sysinfo.Observation{TargetID: "app01", SysUpTimeTicks: ticks}); err != nil {
			t.Fatalf("PublishSysInfo: %v", err)
		}
	}
	if err := p.PublishHostResources(ctx, hostresources.Observation{
		TargetID: "app01", Processors: []hostresources.Processor{{Index: 1, LoadPct: 95}},
	}); err != nil {
		t.Fatalf("PublishHostResources: %v", err)
	}
	if err := p.PublishIfTable(ctx, iftable.Observation{TargetID: "app01"}); err != nil {
		t.Fatalf("PublishIfTable: %v", err)
	}
	if err := p.PublishSTP(ctx, stp.Observation{TargetID: "app01"}); err != nil {
		t.Fatalf("PublishSTP: %v", err)
	}
	var defs []string
	for _, d := range p.take() {
		defs = append(defs, d.DefKey)
	}
	if want := []string{snmpanomaly.DefDeviceRebooted, snmpanomaly.DefHighCPU}; !slices.Equal(defs, want) {
		t.Errorf("detected %v, want %v", defs, want)
	}
	if again := p.take(); len(again) != 0 {
		t.Errorf("a second take = %v, want none", again)
	}
	if want := []string{"sys_info", "sys_info", "host_resources", "if_table", "stp"}; !slices.Equal(log.kinds, want) {
		t.Errorf("handed on %v, want %v", log.kinds, want)
	}
}

func TestRowRecorderCountsPSEPorts(t *testing.T) {
	t.Parallel()
	recorder, log := newRowRecorder("")
	if err := recorder.PublishPoE(context.Background(), poe.Observation{Ports: []poe.Port{
		{Group: 1, Port: 1}, {Group: 1, Port: 2}, {Group: 2, Port: 1},
	}}); err != nil {
		t.Fatalf("PublishPoE: %v", err)
	}
	if recorder.rows != 3 {
		t.Errorf("rows = %d, want 3 (one per pethPsePortTable row)", recorder.rows)
	}
	if !slices.Equal(log.kinds, []string{sink.KindPoE}) {
		t.Errorf("stored kinds = %q, want poe", log.kinds)
	}
}

func TestPoEAlertFindings(t *testing.T) {
	t.Parallel()
	loss := packPoELoss{Device: "acc1", Interface: "Te1/0/2", Powered: "ap2", Seconds: 45}
	lost := func(source string, port int) *alerts.Alert {
		evidence, _ := json.Marshal(alerts.PoEPowerLostEvidence{Group: 1, Port: port, DetectionStatus: 4})
		return &alerts.Alert{
			Rule: alerts.RulePoEPowerLost, Source: source, Metadata: string(evidence),
			Title: fmt.Sprintf("PoE power lost on %s port 1/%d", source, port),
		}
	}
	down := func(source, iface string) *alerts.Alert {
		return &alerts.Alert{Rule: ifaceDownRule, Source: source, Title: "Interface " + iface + " down on " + source}
	}
	linkDown := down("core", "Gi0/2")
	tests := []struct {
		name     string
		loss     packPoELoss
		raised   []*alerts.Alert
		rest     []*alerts.Alert
		findings []string
	}{
		{
			name:   "the loss and its carrier, beside the link fault",
			loss:   loss,
			raised: []*alerts.Alert{lost("acc1", 10002), down("acc1", "Te1/0/2"), linkDown},
			rest:   []*alerts.Alert{linkDown},
		},
		{
			name:   "no power cut in the pack",
			raised: []*alerts.Alert{linkDown, lost("acc1", 10002)},
			rest:   []*alerts.Alert{linkDown, lost("acc1", 10002)},
		},
		{
			name:   "nothing raised",
			loss:   loss,
			raised: []*alerts.Alert{linkDown},
			rest:   []*alerts.Alert{linkDown},
			findings: []string{
				"alerts: no poe.power_lost for acc1 Te1/0/2, which NIAC cut the power on",
				"alerts: no iface.down for acc1 Te1/0/2, which NIAC cut the power on",
			},
		},
		{
			name:     "a loss on another port is not this one",
			loss:     loss,
			raised:   []*alerts.Alert{lost("acc1", 10003), down("acc1", "Te1/0/2")},
			rest:     []*alerts.Alert{lost("acc1", 10003)},
			findings: []string{"alerts: no poe.power_lost for acc1 Te1/0/2, which NIAC cut the power on"},
		},
		{
			name:     "the same port on another switch is not this one",
			loss:     loss,
			raised:   []*alerts.Alert{lost("acc2", 10002), lost("acc1", 10002), down("acc1", "Te1/0/2")},
			rest:     []*alerts.Alert{lost("acc2", 10002)},
			findings: nil,
		},
		{
			name:     "an interface whose name extends the cut one",
			loss:     loss,
			raised:   []*alerts.Alert{lost("acc1", 10002), down("acc1", "Te1/0/20")},
			rest:     []*alerts.Alert{down("acc1", "Te1/0/20")},
			findings: []string{"alerts: no iface.down for acc1 Te1/0/2, which NIAC cut the power on"},
		},
		{
			name: "evidence that does not decode names no port",
			loss: loss,
			raised: []*alerts.Alert{
				{Rule: alerts.RulePoEPowerLost, Source: "acc1", Metadata: "{"},
				down("acc1", "Te1/0/2"),
			},
			rest:     []*alerts.Alert{{Rule: alerts.RulePoEPowerLost, Source: "acc1", Metadata: "{"}},
			findings: []string{"alerts: no poe.power_lost for acc1 Te1/0/2, which NIAC cut the power on"},
		},
		{
			name: "raised twice",
			loss: loss,
			raised: []*alerts.Alert{
				lost("acc1", 10002), lost("acc1", 10002), down("acc1", "Te1/0/2"), down("acc1", "Te1/0/2"),
			},
			rest: []*alerts.Alert{},
			findings: []string{
				"alerts: 2 poe.power_lost alerts for acc1 Te1/0/2, want one",
				"alerts: 2 iface.down alerts for acc1 Te1/0/2, want one",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rest, findings := poeAlertFindings(tt.loss, 10002, tt.raised)
			if !slices.EqualFunc(rest, tt.rest, func(a, b *alerts.Alert) bool {
				return a.Rule == b.Rule && a.Source == b.Source && a.Title == b.Title
			}) {
				t.Errorf("rest = %v, want %v", alertTitles(rest), alertTitles(tt.rest))
			}
			if !slices.Equal(findings, tt.findings) {
				t.Errorf("findings = %q, want %q", findings, tt.findings)
			}
		})
	}
}

func alertTitles(raised []*alerts.Alert) []string {
	titles := make([]string, 0, len(raised))
	for _, alert := range raised {
		titles = append(titles, alert.Rule+": "+alert.Title)
	}
	return titles
}

func TestPoEClearFindings(t *testing.T) {
	t.Parallel()
	loss := packPoELoss{Device: "acc1", Interface: "Te1/0/2", Powered: "ap2", Seconds: 45}
	delivering := []poe.Port{
		{Group: 1, Port: 10001, AdminEnabled: true, DetectionStatus: poe.DetectionDeliveringPower},
		{Group: 1, Port: 10002, AdminEnabled: true, DetectionStatus: poe.DetectionDeliveringPower},
	}
	tests := []struct {
		name   string
		ports  []poe.Port
		raised []*alerts.Alert
		want   []string
	}{
		{name: "power back and nothing raised", ports: delivering},
		{
			name:  "the port still faulted",
			ports: []poe.Port{{Group: 1, Port: 10002, AdminEnabled: true, DetectionStatus: poe.DetectionFault}},
			want: []string{
				"clear: acc1 Te1/0/2 reads detection status 4 once NIAC restored power, want deliveringPower(3)",
			},
		},
		{
			name:  "the switch no longer serves the port",
			ports: delivering[:1],
			want:  []string{"clear: acc1 serves no PSE row for port 10002 once NIAC restored power"},
		},
		{
			name:  "the loss reported again",
			ports: delivering,
			raised: []*alerts.Alert{{
				Rule: alerts.RulePoEPowerLost, Source: "acc1", Title: "PoE power lost on acc1 port 1/10002",
			}},
			want: []string{
				`clear: poe.power_lost on acc1 ("PoE power lost on acc1 port 1/10002") after NIAC restored power`,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := poeClearFindings(loss, 10002, tt.ports, tt.raised); !slices.Equal(got, tt.want) {
				t.Errorf("findings = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPromiseWithout(t *testing.T) {
	t.Parallel()
	baseline := []packResult{
		{Collector: "if_table", Agent: "acc1", Rows: 52},
		{Collector: "if_table", Agent: "ap2", Rows: 3},
		{Collector: "sys_info", Agent: "ap2", Rows: 1},
		{Collector: "if_table", Agent: "ap3", Err: errors.New("timeout")},
	}
	promise := packObservation{Devices: 3, Rows: 58}
	if got := promiseWithout(promise, baseline, "if_table", "ap2"); got != (packObservation{Devices: 2, Rows: 55}) {
		t.Errorf("without ap2 = %+v, want 2 devices, 55 rows", got)
	}
	if got := promiseWithout(promise, baseline, "if_table", "ap3"); got != promise {
		t.Errorf("without ap3, which served nothing = %+v, want the promise unchanged", got)
	}
}

func TestPoERecorderKeepsPortsAndIndexes(t *testing.T) {
	t.Parallel()
	log := &observationLog{}
	recorder := newPoERecorder(sink.New(log, slog.New(slog.DiscardHandler), nil))
	ctx := context.Background()
	if err := recorder.PublishIfTable(ctx, iftable.Observation{TargetID: "acc1", Rows: []iftable.Row{
		{IfIndex: 10001, IfName: "Te1/0/1"}, {IfIndex: 10002, IfName: "Te1/0/2"},
	}}); err != nil {
		t.Fatalf("PublishIfTable: %v", err)
	}
	ports := []poe.Port{{Group: 1, Port: 10002, DetectionStatus: poe.DetectionFault}}
	if err := recorder.PublishPoE(ctx, poe.Observation{TargetID: "acc1", Ports: ports}); err != nil {
		t.Fatalf("PublishPoE: %v", err)
	}
	if index, ok := recorder.portOf("acc1", "Te1/0/2"); !ok || index != 10002 {
		t.Errorf("portOf(acc1, Te1/0/2) = %d, %v, want 10002", index, ok)
	}
	if _, ok := recorder.portOf("acc1", "Te1/0/9"); ok {
		t.Error("portOf found an interface acc1 does not have")
	}
	if got := recorder.portsOf("acc1"); !slices.Equal(got, ports) {
		t.Errorf("portsOf(acc1) = %+v, want %+v", got, ports)
	}
	if !slices.Equal(log.kinds, []string{sink.KindIfTable, sink.KindPoE}) {
		t.Errorf("handed on %v, want if_table then poe", log.kinds)
	}
}

// The baseline poll must detect exactly what the manifest declares: a
// declared condition with no detection is a finding, so is a detection the
// manifest does not declare, and so is a declaration under a rule the suite
// cannot check.
func TestBaselineFindings(t *testing.T) {
	t.Parallel()
	datastore := func(index int) packBaselineCondition {
		return packBaselineCondition{
			Rule: snmpanomaly.DefHighDisk, Device: "MED-ESX01", StorageIndex: index,
			StorageDescr: fmt.Sprintf("/vmfs/volumes/datastore-%02d", index),
		}
	}
	disk := func(subject string) anomaly.Detection {
		return anomaly.Detection{
			DefKey: snmpanomaly.DefHighDisk, Subject: anomaly.SubjectRef{ID: subject},
			Evidence: map[string]string{snmpanomaly.EvidenceFinding: "full on " + subject},
		}
	}
	tests := []struct {
		name     string
		declared []packBaselineCondition
		got      []anomaly.Detection
		find     []string
	}{
		{name: "nothing declared, nothing detected"},
		{
			name:     "every declared condition detected",
			declared: []packBaselineCondition{datastore(6), datastore(9)},
			got:      []anomaly.Detection{disk("MED-ESX01/storage/6"), disk("MED-ESX01/storage/9")},
		},
		{
			name:     "a declared condition not detected",
			declared: []packBaselineCondition{datastore(6), datastore(9)},
			got:      []anomaly.Detection{disk("MED-ESX01/storage/6")},
			find: []string{"anomalies: no snmp-high-disk for MED-ESX01/storage/9, " +
				"which NIAC declares as its baseline (/vmfs/volumes/datastore-09)"},
		},
		{
			name:     "a detection the manifest does not declare",
			declared: []packBaselineCondition{datastore(6)},
			got:      []anomaly.Detection{disk("MED-ESX01/storage/6"), disk("MED-ESX01/storage/10")},
			find: []string{`anomalies: snmp-high-disk on MED-ESX01/storage/10 ` +
				`("full on MED-ESX01/storage/10"), which the faults do not explain`},
		},
		{
			name: "nothing declared but something detected",
			got:  []anomaly.Detection{disk("MED-ESX01/storage/6")},
			find: []string{`anomalies: snmp-high-disk on MED-ESX01/storage/6 ` +
				`("full on MED-ESX01/storage/6"), which the faults do not explain`},
		},
		{
			name: "a rule the suite cannot check",
			declared: []packBaselineCondition{{
				Rule: snmpanomaly.DefHighMemory, Device: "NAS01", StorageIndex: 1, StorageDescr: "Physical memory",
			}},
			find: []string{"baseline: NIAC declares snmp-high-memory on NAS01 storage 1 (Physical memory), " +
				"a rule this suite cannot check"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			want, findings := baselineDetections(tt.declared)
			findings = append(findings, detectionFindings(want, tt.got)...)
			if !slices.Equal(findings, tt.find) {
				t.Errorf("findings = %q, want %q", findings, tt.find)
			}
		})
	}
}
