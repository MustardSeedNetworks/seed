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
	"github.com/MustardSeedNetworks/seed/internal/polling/observation"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/fdb"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/hostresources"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/lldp"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/routing"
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
// ip_sla are the ones NIAC's manifest does not count yet.
func TestCollectorsAreTheNamesNIACKeysBy(t *testing.T) {
	t.Parallel()
	var names []string
	for _, collector := range orchestrator.Collectors(nopClientFactory, &rowRecorder{}, at) {
		names = append(names, collector.Name())
	}
	want := []string{
		"sys_info", "if_table", "lldp", "cdp", "fdp", "arp", "fdb", "routing", "host_resources", "bgp4_mib", "stp",
		"ip_sla",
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
	change := packSTPChange{Device: "dist"}
	down := func(source, iface string) *alerts.Alert {
		return &alerts.Alert{Rule: ifaceDownRule, Source: source, Title: "Interface " + iface + " down on " + source}
	}
	topology := func(source string) *alerts.Alert {
		return &alerts.Alert{
			Rule: alerts.RuleSTPTopologyChange, Source: source, Title: "Spanning-tree topology change on " + source,
		}
	}
	tests := []struct {
		name   string
		raised []*alerts.Alert
		want   []string
	}{
		{
			name:   "each fault once",
			raised: []*alerts.Alert{down("core", "Gi0/2"), topology("dist")},
		},
		{
			name: "nothing raised",
			want: []string{
				"alerts: no iface.down for core Gi0/2, which NIAC took down",
				"alerts: no stp.topology_change for dist, which NIAC signalled a topology change on",
			},
		},
		{
			name:   "the topology change is missing",
			raised: []*alerts.Alert{down("core", "Gi0/2")},
			want:   []string{"alerts: no stp.topology_change for dist, which NIAC signalled a topology change on"},
		},
		{
			name:   "the link fault is missing",
			raised: []*alerts.Alert{topology("dist")},
			want:   []string{"alerts: no iface.down for core Gi0/2, which NIAC took down"},
		},
		{
			name:   "an interface whose name extends the faulted one",
			raised: []*alerts.Alert{down("core", "Gi0/20"), topology("dist")},
			want: []string{
				`alerts: iface.down on core ("Interface Gi0/20 down on core"), which the faults do not explain`,
				"alerts: no iface.down for core Gi0/2, which NIAC took down",
			},
		},
		{
			name:   "the same interface on another device",
			raised: []*alerts.Alert{down("core", "Gi0/2"), down("dist", "Gi0/2"), topology("dist")},
			want: []string{
				`alerts: iface.down on dist ("Interface Gi0/2 down on dist"), which the faults do not explain`,
			},
		},
		{
			name:   "a topology change on another bridge",
			raised: []*alerts.Alert{down("core", "Gi0/2"), topology("dist"), topology("acc1")},
			want: []string{
				`alerts: stp.topology_change on acc1 ("Spanning-tree topology change on acc1"), which the faults do not explain`,
			},
		},
		{
			name: "another rule on the faulted device",
			raised: []*alerts.Alert{
				down("core", "Gi0/2"), topology("dist"),
				{Rule: "storage.high", Source: "core", Title: "Filesystem / high on core"},
			},
			want: []string{
				`alerts: storage.high on core ("Filesystem / high on core"), which the faults do not explain`,
			},
		},
		{
			name:   "raised twice",
			raised: []*alerts.Alert{down("core", "Gi0/2"), down("core", "Gi0/2"), topology("dist"), topology("dist")},
			want: []string{
				"alerts: 2 iface.down alerts for core Gi0/2, want one",
				"alerts: 2 stp.topology_change alerts for dist, want one",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := alertFindings(fault, change, tt.raised); !slices.Equal(got, tt.want) {
				t.Errorf("findings = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestResourceAlertFindings(t *testing.T) {
	t.Parallel()
	targets := resourceTargets{Device: "app01", MemoryIndex: 10, DiskIndex: 20, Prefix: "10.0.0.0/24"}
	storage := func(rule, source string, index uint32) *alerts.Alert {
		return &alerts.Alert{
			Rule: rule, Source: source, Title: fmt.Sprintf("Filesystem %d on %s", index, source),
			Metadata: fmt.Sprintf(`{"index":%d}`, index),
		}
	}
	memory := &alerts.Alert{
		Rule: alerts.RuleStorageHigh, Source: "app01", Title: "Memory 10 on app01",
		Metadata: `{"index":10,"memory":true}`,
	}
	disk := storage(alerts.RuleStorageCritical, "app01", 20)
	withdrawn := func(prefixes ...string) *alerts.Alert {
		routes := make([]alerts.RouteWithdrawal, 0, len(prefixes))
		for _, prefix := range prefixes {
			routes = append(routes, alerts.RouteWithdrawal{Prefix: prefix})
		}
		evidence, err := json.Marshal(alerts.RouteWithdrawnEvidence{Withdrawn: len(routes), Routes: routes})
		if err != nil {
			t.Fatal(err)
		}
		return &alerts.Alert{
			Rule: alerts.RuleRouteWithdrawn, Source: "app01", Title: "route(s) withdrawn", Metadata: string(evidence),
		}
	}
	mask := withdrawn("10.0.0.0/24")
	noMask := "alerts: no route.withdrawn for app01 10.0.0.0/24, which NIAC faulted with bad_mask"
	noMemory := "alerts: no storage.high for app01 hrStorage 10, which NIAC faulted with memory_percent"
	noDisk := "alerts: no storage.critical for app01 hrStorage 20, which NIAC faulted with disk_percent"
	tests := []struct {
		name   string
		raised []*alerts.Alert
		want   []string
	}{
		{name: "each fault once", raised: []*alerts.Alert{memory, disk, mask}},
		{
			name:   "the faulted prefix among others",
			raised: []*alerts.Alert{memory, disk, withdrawn("10.9.0.0/16", "10.0.0.0/24")},
		},
		{
			name:   "another route withdrawn",
			raised: []*alerts.Alert{memory, disk, withdrawn("10.9.0.0/16")},
			want: []string{
				`alerts: route.withdrawn on app01 ("route(s) withdrawn"), which the faults do not explain`,
				noMask,
			},
		},
		{
			name:   "memory worded as a filesystem",
			raised: []*alerts.Alert{storage(alerts.RuleStorageHigh, "app01", 10), disk, mask},
			want: []string{
				`alerts: storage.high on app01 ("Filesystem 10 on app01"), which the faults do not explain`,
				noMemory,
			},
		},
		{name: "nothing raised", want: []string{noMemory, noDisk, noMask}},
		{
			name:   "the disk only reaches high",
			raised: []*alerts.Alert{memory, storage(alerts.RuleStorageHigh, "app01", 20), mask},
			want: []string{
				`alerts: storage.high on app01 ("Filesystem 20 on app01"), which the faults do not explain`,
				noDisk,
			},
		},
		{
			name:   "the memory row reaches critical",
			raised: []*alerts.Alert{storage(alerts.RuleStorageCritical, "app01", 10), disk, mask},
			want: []string{
				`alerts: storage.critical on app01 ("Filesystem 10 on app01"), which the faults do not explain`,
				noMemory,
			},
		},
		{
			name:   "the healthy control alerts",
			raised: []*alerts.Alert{memory, disk, mask, storage(alerts.RuleStorageHigh, "app02", 10)},
			want: []string{
				`alerts: storage.high on app02 ("Filesystem 10 on app02"), which the faults do not explain`,
			},
		},
		{
			name:   "another rule on the faulted device",
			raised: []*alerts.Alert{memory, disk, mask, {Rule: alerts.RuleBGPFlap, Source: "app01", Title: "r"}},
			want:   []string{`alerts: bgp.flap on app01 ("r"), which the faults do not explain`},
		},
		{
			name: "evidence that does not decode",
			raised: []*alerts.Alert{
				{Rule: alerts.RuleStorageHigh, Source: "app01", Title: "t", Metadata: "{"}, disk, mask,
			},
			want: []string{`alerts: storage.high on app01 ("t"), which the faults do not explain`, noMemory},
		},
		{
			name:   "raised twice",
			raised: []*alerts.Alert{memory, memory, disk, mask},
			want:   []string{"alerts: 2 storage.high alerts for app01 hrStorage 10, want one"},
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
