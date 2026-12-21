package orchestrator_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/anomaly/alertbridge"
	"github.com/MustardSeedNetworks/seed/internal/database"
	dhcpanomaly "github.com/MustardSeedNetworks/seed/internal/dhcp/anomaly"
	discoveryanomaly "github.com/MustardSeedNetworks/seed/internal/discovery/anomaly"
)

// The addressing legs run three scenarios the harness writes: a
// duplicate IPv4 address NIAC injects and clears on one host, a DHCP
// server that is not on seed's known list starting and then stopping its
// offers, and one server's mask widened and then restored. Seed's discovery
// sweep and problem detector must open one duplicate-IP anomaly and resolve it
// after the clear, and one bad-mask anomaly for the widened address, resolved
// once the mask is restored; its rogue DHCP detector one rogue DHCP anomaly,
// resolved once the server has been quiet for the detector's window. Each
// anomaly must raise one alert through the anomaly alert bridge, resolved with
// it. The live halves need a running simulation and privilege for ARP and DHCP
// capture, and live in
// conflict_acceptance_niac_test.go; this file decides the verdict.

// duplicateTargets is what scripts/snmp-acceptance-niac.sh hands the
// duplicate-IP leg: the interface seed sweeps from, the owner's address the
// claimer also answers for, and both hardware addresses.
type duplicateTargets struct {
	Interface  string `json:"interface"`
	Address    string `json:"address"`
	OwnerMAC   string `json:"ownerMac"`
	ClaimerMAC string `json:"claimerMac"`
}

// maskTargets is what scripts/snmp-acceptance-niac.sh hands the bad-mask leg:
// the interface seed sweeps from, every SNMP agent on the network, and the
// faulted address with the prefix length NIAC serves for it and the one its
// network uses.
type maskTargets struct {
	Interface   string      `json:"interface"`
	Agents      []packAgent `json:"agents"`
	Device      string      `json:"device"`
	Address     string      `json:"address"`
	PrefixBits  int         `json:"prefixBits"`
	NetworkBits int         `json:"networkBits"`
}

// expectedCondition is one alert a check point expects stored: its rule (the
// anomaly type), its subject, and whether its condition has ended by then.
type expectedCondition struct {
	Rule     string
	Source   string
	Resolved bool
}

func (e expectedCondition) String() string {
	state := "open"
	if e.Resolved {
		state = "resolved"
	}
	return fmt.Sprintf("%s for %s %s", e.Rule, e.Source, state)
}

// conditionFindings compares every alert stored by a check point with the
// ones it expects: each exactly once and in the expected state, and nothing
// else, since the scenario has no other fault.
func conditionFindings(phase string, stored []*alerts.Alert, want []expectedCondition) []string {
	var findings []string
	matched := make([]bool, len(stored))
	for _, w := range want {
		var hits []*alerts.Alert
		for i, alert := range stored {
			if alert.Rule == w.Rule && alert.Source == w.Source {
				matched[i] = true
				hits = append(hits, alert)
			}
		}
		switch {
		case len(hits) == 0:
			findings = append(findings, fmt.Sprintf("%s alerts: no %s", phase, w))
		case len(hits) > 1:
			findings = append(findings, fmt.Sprintf("%s alerts: %s raised %d times, want once",
				phase, w.Rule+" for "+w.Source, len(hits)))
		case hits[0].Resolved != w.Resolved:
			findings = append(findings, fmt.Sprintf("%s alerts: want %s, it is not", phase, w))
		}
	}
	for i, alert := range stored {
		if !matched[i] {
			findings = append(findings, fmt.Sprintf("%s alerts: %s on %s (%q), which no active fault explains",
				phase, alert.Rule, alert.Source, alert.Title))
		}
	}
	return findings
}

// expectedAnomaly is one anomaly a check point expects open.
type expectedAnomaly struct {
	DefKey  string
	Subject anomaly.SubjectRef
}

func (e expectedAnomaly) String() string {
	return fmt.Sprintf("%s on %s %s", e.DefKey, e.Subject.Kind, e.Subject.ID)
}

// anomalyFindings compares the open anomalies at a check point with the ones
// it expects: each exactly once, and nothing else.
func anomalyFindings(phase string, active []anomaly.Anomaly, want []expectedAnomaly) []string {
	var findings []string
	matched := make([]bool, len(active))
	for _, w := range want {
		hits := 0
		for i, a := range active {
			if a.DefKey == w.DefKey && a.Subject == w.Subject {
				matched[i] = true
				hits++
			}
		}
		if hits != 1 {
			findings = append(findings, fmt.Sprintf("%s anomalies: %s open %d times, want once", phase, w, hits))
		}
	}
	for i, a := range active {
		if !matched[i] {
			findings = append(findings, fmt.Sprintf("%s anomalies: %s open, which no active fault explains",
				phase, expectedAnomaly{DefKey: a.DefKey, Subject: a.Subject}))
		}
	}
	return findings
}

// alertEvidence decodes the evidence the anomaly alert bridge stored with an
// alert.
func alertEvidence(alert *alerts.Alert) (map[string]string, error) {
	var evidence map[string]string
	err := json.Unmarshal([]byte(alert.Metadata), &evidence)
	return evidence, err
}

// duplicateEvidenceFindings checks the duplicate-IP alert for the address
// names exactly the owner and the claimer.
func duplicateEvidenceFindings(phase string, stored []*alerts.Alert, targets duplicateTargets) []string {
	want := []string{targets.OwnerMAC, targets.ClaimerMAC}
	slices.Sort(want)
	for _, alert := range stored {
		if alert.Rule != discoveryanomaly.DefDuplicateIP || alert.Source != targets.Address {
			continue
		}
		evidence, err := alertEvidence(alert)
		if err != nil {
			return []string{fmt.Sprintf("%s evidence: %v", phase, err)}
		}
		if macs := strings.Split(evidence[discoveryanomaly.EvidenceMACs], ","); !slices.Equal(macs, want) {
			return []string{fmt.Sprintf("%s evidence: %s is claimed by %v, want %v",
				phase, targets.Address, macs, want)}
		}
	}
	return nil
}

// maskEvidenceFindings checks the bad-mask alert for the faulted address
// carries the prefix length NIAC served and the one its network uses.
func maskEvidenceFindings(phase string, stored []*alerts.Alert, targets maskTargets) []string {
	for _, alert := range stored {
		if alert.Rule != discoveryanomaly.DefBadMask || alert.Source != targets.Address {
			continue
		}
		evidence, err := alertEvidence(alert)
		if err != nil {
			return []string{fmt.Sprintf("%s evidence: %v", phase, err)}
		}
		if evidence["value"] != strconv.Itoa(targets.PrefixBits) ||
			evidence["threshold"] != strconv.Itoa(targets.NetworkBits) {
			return []string{fmt.Sprintf("%s evidence: %s is /%s against /%s, want /%d against /%d",
				phase, targets.Address, evidence["value"], evidence["threshold"],
				targets.PrefixBits, targets.NetworkBits)}
		}
	}
	return nil
}

// rogueEvidenceFindings checks the interface's rogue DHCP alert lists exactly
// the rogue servers expected, never the authorized one.
func rogueEvidenceFindings(phase string, stored []*alerts.Alert, iface string, rogues []string) []string {
	for _, alert := range stored {
		if alert.Rule != dhcpanomaly.DefRogueServer || alert.Source != iface {
			continue
		}
		evidence, err := alertEvidence(alert)
		if err != nil {
			return []string{fmt.Sprintf("%s evidence: %v", phase, err)}
		}
		listed := strings.Split(evidence[dhcpanomaly.EvidenceServers], ",")
		total, _ := strconv.Atoi(evidence[dhcpanomaly.EvidenceTotal])
		if !slices.Equal(listed, rogues) || total != len(rogues) {
			return []string{fmt.Sprintf("%s evidence: %s lists %v of %d rogue servers, want %v",
				phase, iface, listed, total, rogues)}
		}
	}
	return nil
}

// anomalyPlatform builds the shared anomaly engine over defs as seed runs it:
// persisted in db, with a started anomaly alert bridge raising the alerts.
func anomalyPlatform(t *testing.T, db *database.DB, defs []anomaly.Def) *anomaly.Coordinator {
	t.Helper()
	catalog, err := anomaly.NewCatalog(defs...)
	if err != nil {
		t.Fatal(err)
	}
	coord := anomaly.NewCoordinator(anomaly.NewEngine(catalog), db.Anomalies())
	bridge, err := alertbridge.New(db.Alerts(), db.Alerts(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = bridge.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	coord.SetAlertSink(bridge)
	return coord
}

// checkConflicts compares the open wired anomalies and every stored alert at
// a check point with the ones expected.
func checkConflicts(
	t *testing.T, db *database.DB, phase string, open []expectedAnomaly, stored []expectedCondition,
) []string {
	t.Helper()
	active, err := db.Anomalies().ActiveBySource(t.Context(), anomaly.SourceWired)
	if err != nil {
		t.Fatalf("list anomalies: %v", err)
	}
	for _, a := range active {
		t.Logf("%s anomalies: %s on %s %s: %s", phase, a.DefKey, a.Subject.Kind, a.Subject.ID,
			a.Evidence[anomaly.EvidenceFinding])
	}
	return append(anomalyFindings(phase, active, open), conditionFindings(phase, storedAlerts(t, db, phase), stored)...)
}

// storedAlerts lists every alert seed has stored, logging each.
func storedAlerts(t *testing.T, db *database.DB, phase string) []*alerts.Alert {
	t.Helper()
	all, err := db.Alerts().List(t.Context(), alerts.ListOptions{})
	if err != nil {
		t.Fatalf("list alerts: %v", err)
	}
	for _, alert := range all {
		state := "open"
		if alert.Resolved {
			state = "resolved"
		}
		t.Logf("%s alerts: %s on %s %s: %s", phase, alert.Rule, alert.Source, state, alert.Title)
	}
	return all
}
