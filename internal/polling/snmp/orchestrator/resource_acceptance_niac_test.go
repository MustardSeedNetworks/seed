//go:build niacacceptance

// Built only by scripts/snmp-acceptance-niac.sh, which starts the simulation
// this needs; see pack_acceptance_niac_test.go for why it has its own tag.

package orchestrator_test

import (
	"log/slog"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/alerts/pipeline"
	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/sink"
)

// rateWindow is how far apart the two polls inside a phase are: the anomaly
// rules rate counters between two polls, so a rate wholly inside the faults
// needs both of them there.
const rateWindow = 12 * time.Second

// TestNIACResourceFaults is seed's consumer check for NIAC's device faults
// (niac plan P2-4): NIAC's resource-pressure scenario, its two servers polled
// through two phases on one of them. The first fills its memory and disk,
// loads its processors, widens its interface's mask, and puts FCS errors and
// traffic on that interface. Seed's alert pipeline must raise route.withdrawn
// for the replaced connected route, and nothing else; its SNMP anomaly rules
// (S6-3) must detect the memory, disk, CPU, FCS errors and utilization, and
// nothing else, and each must raise one alert through the anomaly-to-alert
// bridge. Once the phase ends, every reading must be back at its baseline,
// nothing raised or detected over two polls taken after it, and every bridged
// alert resolved. The second phase restarts the server: the anomaly rules must
// detect the restart and the bridge raise its alert, and nothing else may be
// raised. scripts/snmp-acceptance-niac.sh starts the scenario and
// runs this with SEED_NIAC_RESOURCE_TARGETS, SEED_NIAC_POLLER_MAC,
// SEED_NIAC_FAULT_AT, SEED_NIAC_CLEAR_AT and SEED_NIAC_REBOOT_AT set.
func TestNIACResourceFaults(t *testing.T) {
	targets, poller, due := resourceInputs(t)
	db := dbtest.Open(t)
	detecting := newDetectingPublisher(sink.New(db.SNMPObservations(), slog.New(slog.DiscardHandler), nil))
	watcher, err := pipeline.NewObservationPipeline(pipeline.ObservationConfig{
		Observations: db.SNMPObservations(), Alerts: db.Alerts(), Settings: db.Settings(),
		Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("observation pipeline: %v", err)
	}
	leg := &resourceLeg{
		t: t, db: db, targets: targets, poller: poller,
		recorder: newHostRecorder(detecting), detecting: detecting, watcher: watcher,
	}
	// Every poll's detections also go through the anomaly-to-alert bridge.
	bridged, phaseAlerts := newBridgedAlerts(t), alerting(targets.phaseDetections())
	if len(phaseAlerts) == 0 {
		t.Fatal("no detection the faults explain raises an alert; the bridged-alert check would assert nothing")
	}
	poll, awaitPast := bridged.bridging(t, leg.poll), leg.awaitPast

	baseline, raised, detected := poll("baseline")
	faulted := baseline[targets.Device]
	for _, index := range []uint32{targets.MemoryIndex, targets.DiskIndex} {
		if _, ok := faulted.Used[index]; !ok {
			t.Fatalf("%s serves no hrStorage row %d; its checks would assert nothing", targets.Device, index)
		}
	}
	if !slices.Contains(faulted.Prefixes, targets.Prefix) {
		t.Fatalf("%s routes no %s; the mask check would assert nothing", targets.Device, targets.Prefix)
	}
	if len(faulted.Load) == 0 {
		t.Fatalf("%s serves no processor load; the CPU check would assert nothing", targets.Device)
	}
	findings := unexplainedAlerts(raised)
	findings = append(findings, detectionFindings(nil, detected)...)

	awaitPast(due.fault, due.fault.Add(faultGrace), "baseline")
	_, raisedFirst, detectedFirst := poll("faulted")
	awaitPast(due.clear, due.fault.Add(faultGrace+rateWindow), "faulted")
	_, raisedSecond, detectedSecond := poll("faulted again")
	findings = append(findings, resourceAlertFindings(targets, append(raisedFirst, raisedSecond...))...)
	findings = append(findings, detectionFindings(targets.phaseDetections(),
		append(detectedFirst, detectedSecond...))...)
	// Two polls of the faults: still one alert each, and still open.
	findings = append(findings, bridgedAlertFindings(phaseAlerts, bridged.alerts(t), false)...)

	// The first poll after the clear rates counters from a reading taken
	// during the faults, so it may still detect them; nothing else.
	awaitPast(due.clear, due.clear.Add(faultGrace), "faulted again")
	_, raisedClearing, detectedClearing := poll("clearing")
	findings = append(findings, unexplainedDetections(targets.phaseDetections(), detectedClearing)...)
	awaitPast(due.reboot, due.clear.Add(faultGrace+rateWindow), "clearing")
	clearedAt := time.Now().UTC()
	cleared, raisedCleared, detectedCleared := poll("cleared")
	findings = append(findings, unexplainedAlerts(append(raisedClearing, raisedCleared...))...)
	findings = append(findings, detectionFindings(nil, detectedCleared)...)
	findings = append(findings, clearFindings(baseline, cleared)...)
	// Nothing detected since the clearing poll, so each fault's alert resolves.
	bridged.clear(t, clearedAt)
	resolved := bridged.alerts(t)
	findings = append(findings, bridgedAlertFindings(phaseAlerts, resolved, true)...)

	awaitPast(due.reboot, due.reboot.Add(faultGrace), "cleared")
	_, raisedReboot, detectedReboot := poll("rebooted")
	findings = append(findings, unexplainedAlerts(raisedReboot)...)
	findings = append(findings, detectionFindings(targets.rebootDetections(), detectedReboot)...)
	findings = append(findings, bridgedAlertFindings(alerting(targets.rebootDetections()),
		bridged.alerts(t)[len(resolved):], false)...)

	logBridged(t, targets.Scenario, bridged.alerts(t))
	for _, finding := range findings {
		t.Errorf("%s: %s", targets.Scenario, finding)
	}
	t.Logf("%s: faults on %s: %d findings", targets.Scenario, targets.Device, len(findings))
}

// faultTimes are when the leg's phases are due: the faults, their clear, and
// the reboot.
type faultTimes struct {
	fault, clear, reboot time.Time
}

// resourceInputs reads what scripts/snmp-acceptance-niac.sh hands the test.
func resourceInputs(t *testing.T) (resourceTargets, string, faultTimes) {
	t.Helper()
	targetsPath, poller := os.Getenv("SEED_NIAC_RESOURCE_TARGETS"), os.Getenv("SEED_NIAC_POLLER_MAC")
	var times [3]time.Time
	for i, name := range []string{"SEED_NIAC_FAULT_AT", "SEED_NIAC_CLEAR_AT", "SEED_NIAC_REBOOT_AT"} {
		unix, err := strconv.ParseInt(os.Getenv(name), 10, 64)
		if err != nil {
			t.Fatalf("%s is unset; run scripts/snmp-acceptance-niac.sh", name)
		}
		times[i] = time.Unix(unix, 0)
	}
	if targetsPath == "" || poller == "" {
		t.Fatal("SEED_NIAC_RESOURCE_TARGETS or SEED_NIAC_POLLER_MAC is unset; run scripts/snmp-acceptance-niac.sh")
	}
	var targets resourceTargets
	if err := readJSON(targetsPath, &targets); err != nil {
		t.Fatalf("read targets: %v", err)
	}
	if targets.Device == "" || targets.Interface == "" || len(targets.Agents) < 2 {
		t.Fatal("the harness names no faulted device, interface and healthy control; the check would assert nothing")
	}
	return targets, poller, faultTimes{fault: times[0], clear: times[1], reboot: times[2]}
}

// resourceLeg polls the leg's servers and runs seed's alert pipeline over
// each poll.
type resourceLeg struct {
	t         *testing.T
	db        *database.DB
	targets   resourceTargets
	poller    string
	recorder  *hostRecorder
	detecting *detectingPublisher
	watcher   *pipeline.ObservationPipeline
	seen      int
}

// poll reads the collectors the faults reach, then runs one alert pipeline
// pass; a collect error is a finding, as in the pack acceptance. It returns
// what was read, the alerts the pass added and what the anomaly rules
// detected.
func (l *resourceLeg) poll(phase string) (map[string]hostSnapshot, []*alerts.Alert, []anomaly.Detection) {
	t := l.t
	t.Helper()
	for _, finding := range packFindings(nil, tallyResults(pollPack(t.Context(), l.targets.Agents, l.poller,
		l.recorder, "sys_info", "if_table", "host_resources", "routing"))) {
		t.Errorf("%s %s: %s", l.targets.Scenario, phase, finding)
	}
	hosts, detected := l.recorder.take(), l.detecting.take()
	if err := l.watcher.ScanOnce(t.Context()); err != nil {
		t.Fatalf("%s scan: %v", phase, err)
	}
	raised, err := l.db.Alerts().List(t.Context(), alerts.ListOptions{})
	if err != nil {
		t.Fatalf("list alerts: %v", err)
	}
	// List returns newest first.
	added := slices.Clone(raised[:len(raised)-l.seen])
	slices.Reverse(added)
	l.seen = len(raised)
	for _, agent := range l.targets.Agents {
		t.Logf("%s %s: %s", phase, agent.Name, hosts[agent.Name])
	}
	for _, alert := range added {
		t.Logf("%s raised %s on %s: %s", phase, alert.Rule, alert.Source, alert.Title)
	}
	for _, d := range detected {
		t.Logf("%s detected %s on %s", phase, d.DefKey, d.Subject.ID)
	}
	return hosts, added, detected
}

// awaitPast checks the poll just taken ended before the next phase is due,
// then sleeps until.
func (l *resourceLeg) awaitPast(next, until time.Time, phase string) {
	t := l.t
	t.Helper()
	if !time.Now().Before(next) {
		t.Fatalf("the %s poll ended %s after the next phase was due; space the phases further apart",
			phase, time.Since(next).Round(time.Second))
	}
	t.Logf("%s: %s poll done %s before the next phase was due",
		l.targets.Scenario, phase, time.Until(next).Round(time.Second))
	time.Sleep(time.Until(until))
}
