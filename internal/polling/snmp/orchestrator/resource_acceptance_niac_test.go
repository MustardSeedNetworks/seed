//go:build niacacceptance

// Built only by scripts/snmp-acceptance-niac.sh, which starts the simulation
// this needs; see pack_acceptance_niac_test.go for why it has its own tag.

package orchestrator_test

import (
	"log/slog"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/alerts/pipeline"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/sink"
)

// TestNIACResourceFaults is seed's consumer check for NIAC's device faults
// (niac plan P2-4): NIAC's resource-pressure scenario, its two servers polled
// before, during and after one phase in which NIAC fills one server's memory
// and disk and loads its processors. Seed's alert pipeline must raise
// storage.high for the memory and storage.critical for the disk, and nothing
// else; once the phase ends, every reading must be back at its baseline and
// nothing more raised. bad_mask is left out until NIAC serves the replaced
// connected route over SNMP (niac-go#3308). scripts/snmp-acceptance-niac.sh starts the scenario and runs
// this with SEED_NIAC_RESOURCE_TARGETS, SEED_NIAC_POLLER_MAC,
// SEED_NIAC_FAULT_AT and SEED_NIAC_CLEAR_AT set.
func TestNIACResourceFaults(t *testing.T) {
	targets, poller, faultDue, clearDue := resourceInputs(t)
	db := dbtest.Open(t)
	recorder := newHostRecorder(sink.New(db.SNMPObservations(), slog.New(slog.DiscardHandler), nil))
	watcher, err := pipeline.NewObservationPipeline(pipeline.ObservationConfig{
		Observations: db.SNMPObservations(), Alerts: db.Alerts(), Settings: db.Settings(),
		Logger: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		t.Fatalf("observation pipeline: %v", err)
	}
	// One poll of the collector the faults reach, then one pipeline pass
	// over it; a collect error is a finding, as in the pack acceptance.
	pollAndScan := func(phase string) (map[string]hostSnapshot, []*alerts.Alert) {
		t.Helper()
		for _, finding := range packFindings(nil, tallyResults(
			pollPack(t.Context(), targets.Agents, poller, recorder, "host_resources"))) {
			t.Errorf("%s %s: %s", targets.Scenario, phase, finding)
		}
		hosts := recorder.take()
		if scanErr := watcher.ScanOnce(t.Context()); scanErr != nil {
			t.Fatalf("%s scan: %v", phase, scanErr)
		}
		raised, listErr := db.Alerts().List(t.Context(), alerts.ListOptions{})
		if listErr != nil {
			t.Fatalf("list alerts: %v", listErr)
		}
		for _, agent := range targets.Agents {
			t.Logf("%s %s: %s", phase, agent.Name, hosts[agent.Name])
		}
		return hosts, raised
	}
	awaitPast := func(due, deadline time.Time, phase string) {
		t.Helper()
		if !time.Now().Before(due) {
			t.Fatalf("the %s poll ended %s after the next phase was due; start the faults later",
				phase, time.Since(due).Round(time.Second))
		}
		t.Logf("%s: %s poll done %s before the next phase was due",
			targets.Scenario, phase, time.Until(due).Round(time.Second))
		time.Sleep(time.Until(deadline))
	}

	baseline, raised := pollAndScan("baseline")
	faulted := baseline[targets.Device]
	if _, ok := faulted.Used[targets.MemoryIndex]; !ok {
		t.Fatalf("%s serves no hrStorage row %d; the memory check would assert nothing",
			targets.Device, targets.MemoryIndex)
	}
	if _, ok := faulted.Used[targets.DiskIndex]; !ok {
		t.Fatalf("%s serves no hrStorage row %d; the disk check would assert nothing",
			targets.Device, targets.DiskIndex)
	}
	if len(raised) != 0 {
		t.Fatalf("the baseline raised %d alerts before any fault", len(raised))
	}

	awaitPast(faultDue, faultDue.Add(faultGrace), "baseline")
	_, raised = pollAndScan("faulted")
	findings := resourceAlertFindings(targets, raised)

	awaitPast(clearDue, clearDue.Add(faultGrace), "faulted")
	cleared, after := pollAndScan("cleared")
	for _, alert := range after[len(raised):] {
		findings = append(findings, "clear: "+alert.Rule+" on "+alert.Source+" ("+strconv.Quote(alert.Title)+
			") raised after the faults cleared")
	}
	findings = append(findings, clearFindings(baseline, cleared)...)
	for _, finding := range findings {
		t.Errorf("%s: %s", targets.Scenario, finding)
	}
	t.Logf("%s: faults on %s: %d raised, %d findings", targets.Scenario, targets.Device, len(raised), len(findings))
}

// resourceInputs reads what scripts/snmp-acceptance-niac.sh hands the test.
func resourceInputs(t *testing.T) (resourceTargets, string, time.Time, time.Time) {
	t.Helper()
	targetsPath, poller := os.Getenv("SEED_NIAC_RESOURCE_TARGETS"), os.Getenv("SEED_NIAC_POLLER_MAC")
	faultAt, faultErr := strconv.ParseInt(os.Getenv("SEED_NIAC_FAULT_AT"), 10, 64)
	clearAt, clearErr := strconv.ParseInt(os.Getenv("SEED_NIAC_CLEAR_AT"), 10, 64)
	if targetsPath == "" || poller == "" || faultErr != nil || clearErr != nil {
		t.Fatal("SEED_NIAC_RESOURCE_TARGETS, SEED_NIAC_POLLER_MAC, SEED_NIAC_FAULT_AT or " +
			"SEED_NIAC_CLEAR_AT is unset; run scripts/snmp-acceptance-niac.sh")
	}
	var targets resourceTargets
	if err := readJSON(targetsPath, &targets); err != nil {
		t.Fatalf("read targets: %v", err)
	}
	if targets.Device == "" || len(targets.Agents) < 2 {
		t.Fatal("the harness names no faulted device and healthy control; the check would assert nothing")
	}
	return targets, poller, time.Unix(faultAt, 0), time.Unix(clearAt, 0)
}
