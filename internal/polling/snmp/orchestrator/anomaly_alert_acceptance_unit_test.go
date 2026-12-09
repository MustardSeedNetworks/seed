package orchestrator_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	snmpanomaly "github.com/MustardSeedNetworks/seed/internal/polling/snmp/anomaly"
)

func TestAlerting(t *testing.T) {
	t.Parallel()
	targets := resourceTargets{Device: "app01", Interface: "eth0", MemoryIndex: 10, DiskIndex: 20}
	var defs []string
	for _, w := range alerting(targets.phaseDetections()) {
		defs = append(defs, w.Def)
	}
	// Every SNMP anomaly raises its alert through the bridge.
	if want := targets.phaseDetections(); len(defs) != len(want) {
		t.Errorf("alerting phase detections = %v, want all %d", defs, len(want))
	}
	if got := alerting(packDetections(packSTPChange{Device: "core"}, nil)); len(got) != 1 {
		t.Errorf("a topology change raises %v, want one bridged alert", got)
	}
}

func TestBridgedAlertFindings(t *testing.T) {
	t.Parallel()
	alert := func(def, subject string, resolved bool) *alerts.Alert {
		meta, _ := json.Marshal(map[string]string{alerts.AnomalySubjectID: subject})
		return &alerts.Alert{Rule: def, Title: def + ": " + subject, Metadata: string(meta), Resolved: resolved}
	}
	want := []expectedDetection{
		{snmpanomaly.DefHighCPU, "app01", "faulted with cpu_percent"},
		{snmpanomaly.DefFCSErrors, "app01/eth0", "faulted with fcs_errors"},
	}
	cpu, fcs := alert(snmpanomaly.DefHighCPU, "app01", false), alert(snmpanomaly.DefFCSErrors, "app01/eth0", false)
	cpuDone, fcsDone := alert(
		snmpanomaly.DefHighCPU,
		"app01",
		true,
	), alert(
		snmpanomaly.DefFCSErrors,
		"app01/eth0",
		true,
	)

	tests := []struct {
		name     string
		got      []*alerts.Alert
		resolved bool
		want     []string
	}{
		{name: "one open alert each while faulted", got: []*alerts.Alert{cpu, fcs}},
		{name: "one resolved alert each after the clear", got: []*alerts.Alert{cpuDone, fcsDone}, resolved: true},
		{
			name: "missing alert",
			got:  []*alerts.Alert{cpu},
			want: []string{
				"bridged alerts: no snmp-fcs-errors alert for app01/eth0, which NIAC faulted with fcs_errors",
			},
		},
		{
			name: "duplicate alert",
			got:  []*alerts.Alert{cpu, fcs, alert(snmpanomaly.DefHighCPU, "app01", false)},
			want: []string{"bridged alerts: 2 snmp-high-cpu alerts for app01, want one"},
		},
		{
			name:     "still open after the clear",
			got:      []*alerts.Alert{cpuDone, fcs},
			resolved: true,
			want:     []string{"bridged alerts: snmp-fcs-errors on app01/eth0 still open after the faults cleared"},
		},
		{
			name: "resolved while faulted",
			got:  []*alerts.Alert{cpuDone, fcs},
			want: []string{"bridged alerts: snmp-high-cpu on app01 resolved before the faults cleared"},
		},
		{
			name: "unexplained alert",
			got:  []*alerts.Alert{cpu, fcs, alert(snmpanomaly.DefHighCPU, "app02", false)},
			want: []string{
				`bridged alerts: snmp-high-cpu on app02 ("snmp-high-cpu: app02"), which the faults do not explain`,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := bridgedAlertFindings(want, tt.got, tt.resolved); !slices.Equal(got, tt.want) {
				t.Errorf("findings = %q\nwant       %q", got, tt.want)
			}
		})
	}
}

// TestBridgedAlerts drives the harness's bridge through the leg's phases with
// synthetic detections: a fault seen on two polls raises one alert each, and
// the prune after the clear resolves them.
func TestBridgedAlerts(t *testing.T) {
	t.Parallel()
	targets := resourceTargets{Device: "app01", Interface: "eth0", MemoryIndex: 10, DiskIndex: 20}
	var detected []anomaly.Detection
	for _, w := range targets.phaseDetections() {
		kind := anomaly.SubjectDevice
		if w.Def == snmpanomaly.DefFCSErrors || w.Def == snmpanomaly.DefHighUtilization {
			kind = anomaly.SubjectInterface
		}
		detected = append(detected, anomaly.Detection{
			DefKey: w.Def, Subject: anomaly.SubjectRef{Kind: kind, ID: w.Subject},
			Evidence: map[string]string{snmpanomaly.EvidenceTarget: targets.Device},
		})
	}
	start := time.Now().UTC().Add(-time.Minute)
	want := alerting(targets.phaseDetections())

	b := newBridgedAlerts(t)
	b.observe(t, detected, start)
	poll := b.bridging(t, func(string) (map[string]hostSnapshot, []*alerts.Alert, []anomaly.Detection) {
		return nil, nil, detected
	})
	if _, _, got := poll("faulted again"); len(got) != len(detected) {
		t.Fatalf("bridging returned %d detections, want %d", len(got), len(detected))
	}
	faulted := b.alerts(t)
	if findings := bridgedAlertFindings(want, faulted, false); len(findings) != 0 {
		t.Errorf("faulted: %q", findings)
	}
	// The memory alert says memory, not filesystem (seed#4039).
	for _, a := range faulted {
		if a.Rule == snmpanomaly.DefHighMemory && !strings.HasPrefix(a.Title, "Device memory") {
			t.Errorf("memory alert title %q does not say memory", a.Title)
		}
	}
	// bridging stamps the wall clock, so the clear is after it.
	b.clear(t, time.Now().Add(time.Minute))
	if findings := bridgedAlertFindings(want, b.alerts(t), true); len(findings) != 0 {
		t.Errorf("cleared: %q", findings)
	}

	// The pack leg's one-shot form over the same detections, plus one no
	// fault explains.
	stray := anomaly.Detection{
		DefKey: snmpanomaly.DefDeviceRebooted, Subject: anomaly.SubjectRef{Kind: anomaly.SubjectDevice, ID: "app02"},
	}
	got := openAlertFindings(t, "pack", targets.phaseDetections(), append(slices.Clone(detected), stray))
	wantFindings := []string{
		`bridged alerts: snmp-device-rebooted on app02 ("Device restarted: app02"), which the faults do not explain`,
	}
	if !slices.Equal(got, wantFindings) {
		t.Errorf("pack findings = %q\nwant            %q", got, wantFindings)
	}
}
