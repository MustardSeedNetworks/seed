package orchestrator_test

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/anomaly/alertbridge"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	snmpanomaly "github.com/MustardSeedNetworks/seed/internal/polling/snmp/anomaly"
)

// bridgedAlerts runs a leg's detections through seed's anomaly-to-alert bridge
// the way the daemon does: the shared Coordinator over the SNMP catalog with
// the bridge as its alert sink, started as on a Pro licence. It keeps its own
// database, so the alerts it raises stay apart from the observation pipeline's,
// which the legs already hold to their own expectations.
type bridgedAlerts struct {
	db    *database.DB
	coord *anomaly.Coordinator
}

func newBridgedAlerts(t *testing.T) *bridgedAlerts {
	t.Helper()
	cat, err := anomaly.NewCatalog(snmpanomaly.Defs()...)
	if err != nil {
		t.Fatalf("snmp anomaly catalog: %v", err)
	}
	db := dbtest.Open(t)
	bridge, err := alertbridge.New(db.Alerts(), db.Alerts(), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("anomaly alert bridge: %v", err)
	}
	if startErr := bridge.Start(t.Context()); startErr != nil {
		t.Fatalf("start anomaly alert bridge: %v", startErr)
	}
	coord := anomaly.NewCoordinator(anomaly.NewEngine(cat), db.Anomalies())
	coord.SetAlertSink(bridge)
	return &bridgedAlerts{db: db, coord: coord}
}

// observe hands one poll's detections to the Coordinator, stamped with the
// source as the SNMP producer stamps them.
func (b *bridgedAlerts) observe(t *testing.T, detected []anomaly.Detection, at time.Time) {
	t.Helper()
	for _, d := range detected {
		d.Source = anomaly.SourceSNMP
		if err := b.coord.Observe(t.Context(), d, at); err != nil {
			t.Fatalf("observe %s on %s: %v", d.DefKey, d.Subject.ID, err)
		}
	}
}

// legPoll is one poll of the device-fault leg: what was read, the alerts the
// observation pipeline added and what the anomaly rules detected.
type legPoll func(phase string) (map[string]hostSnapshot, []*alerts.Alert, []anomaly.Detection)

// bridging returns poll that also hands each poll's detections to the
// Coordinator as the poll ends, as the producer does.
func (b *bridgedAlerts) bridging(t *testing.T, poll legPoll) legPoll {
	t.Helper()
	return func(phase string) (map[string]hostSnapshot, []*alerts.Alert, []anomaly.Detection) {
		hosts, raised, detected := poll(phase)
		b.observe(t, detected, time.Now().UTC())
		return hosts, raised, detected
	}
}

// clear resolves every SNMP instance not detected since cutoff: the producer's
// prune, with its half-hour window shortened to the polls the leg has
// already shown detect nothing.
func (b *bridgedAlerts) clear(t *testing.T, cutoff time.Time) {
	t.Helper()
	if _, err := b.coord.Prune(t.Context(), anomaly.SourceSNMP, cutoff); err != nil {
		t.Fatalf("prune snmp anomalies: %v", err)
	}
}

// alerts lists every alert the bridge raised, oldest first.
func (b *bridgedAlerts) alerts(t *testing.T) []*alerts.Alert {
	t.Helper()
	raised, err := b.db.Alerts().List(t.Context(), alerts.ListOptions{})
	if err != nil {
		t.Fatalf("list bridged alerts: %v", err)
	}
	slices.Reverse(raised)
	return raised
}

// openAlertFindings bridges one poll's detections and checks that each of
// want that raises an alert raised exactly one, still open: the pack leg, whose
// faults stay on for the rest of the run. It logs, rather than fails, a pack
// none of whose detections raise an alert, as a pack with no findings of its
// own is not a broken run.
func openAlertFindings(t *testing.T, label string, want []expectedDetection, detected []anomaly.Detection) []string {
	t.Helper()
	want = alerting(want)
	b := newBridgedAlerts(t)
	b.observe(t, detected, time.Now().UTC())
	raised := b.alerts(t)
	logBridged(t, label, raised)
	if len(want) == 0 {
		t.Logf(
			"%s: no detection the faults explain raises an alert; the bridged-alert check asserts only silence",
			label,
		)
	}
	return bridgedAlertFindings(want, raised, false)
}

// logBridged logs one line per bridged alert, so the run's log shows each
// alert the faults raised and whether it resolved.
func logBridged(t *testing.T, label string, raised []*alerts.Alert) {
	t.Helper()
	for _, a := range raised {
		state := "open"
		if a.Resolved {
			state = "resolved"
		}
		t.Logf("%s: bridged alert %s on %s (%s): %s", label, a.Rule, alertSubject(a), state, a.Title)
	}
}

// alerting keeps the expected detections whose catalog entry raises an alert.
// The others (high memory, high disk, a topology change) are reported by the
// observation pipeline's own rules instead.
func alerting(want []expectedDetection) []expectedDetection {
	raises := map[string]bool{}
	for _, d := range snmpanomaly.Defs() {
		raises[d.ID] = d.RaisesAlert
	}
	return slices.DeleteFunc(slices.Clone(want), func(w expectedDetection) bool { return !raises[w.Def] })
}

// bridgedAlertFindings compares the bridge's alerts with the detections that
// must each have raised exactly one: all open while the faults are still
// detected, all resolved once they cleared. An alert none of want explains is
// a finding. want holds only detections that raise alerts (see alerting).
func bridgedAlertFindings(want []expectedDetection, got []*alerts.Alert, resolved bool) []string {
	var findings []string
	for _, a := range got {
		if !slices.ContainsFunc(want, func(w expectedDetection) bool { return w.raised(a) }) {
			findings = append(findings, fmt.Sprintf("bridged alerts: %s on %s (%q), which the faults do not explain",
				a.Rule, alertSubject(a), a.Title))
		}
	}
	for _, w := range want {
		var mine []*alerts.Alert
		for _, a := range got {
			if w.raised(a) {
				mine = append(mine, a)
			}
		}
		switch {
		case len(mine) == 0:
			findings = append(findings, fmt.Sprintf("bridged alerts: no %s alert for %s, which NIAC %s",
				w.Def, w.Subject, w.Fault))
		case len(mine) > 1:
			findings = append(findings, fmt.Sprintf("bridged alerts: %d %s alerts for %s, want one",
				len(mine), w.Def, w.Subject))
		case resolved && !mine[0].Resolved:
			findings = append(findings, fmt.Sprintf("bridged alerts: %s on %s still open after the faults cleared",
				w.Def, w.Subject))
		case !resolved && mine[0].Resolved:
			findings = append(findings, fmt.Sprintf("bridged alerts: %s on %s resolved before the faults cleared",
				w.Def, w.Subject))
		}
	}
	return findings
}

// raised reports whether a is the bridge's alert for this detection.
func (w expectedDetection) raised(a *alerts.Alert) bool {
	return a.Rule == w.Def && alertSubject(a) == w.Subject
}

// alertSubject is the anomaly subject a bridged alert names in its evidence.
func alertSubject(a *alerts.Alert) string {
	var meta map[string]string
	if err := json.Unmarshal([]byte(a.Metadata), &meta); err != nil {
		return ""
	}
	return meta[alerts.AnomalySubjectID]
}
