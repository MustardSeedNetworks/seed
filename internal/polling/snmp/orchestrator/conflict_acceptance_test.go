package orchestrator_test

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
)

// The address-conflict legs run two scenarios the harness writes: a
// duplicate IPv4 address NIAC injects and clears on one host, and a DHCP
// server that is not on seed's known list starting and then stopping its
// offers. Seed's discovery sweep and problem detector must raise one
// ip.duplicate alert and resolve it after the clear, and its rogue DHCP
// detector one dhcp.rogue_server alert, resolved once the server has been
// quiet for the detector's window. The live halves need a running simulation
// and privilege for ARP and DHCP capture, and live in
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

// expectedCondition is one alert a check point expects stored: its rule, its
// subject, and whether its condition has ended by then.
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

// duplicateEvidenceFindings checks the ip.duplicate alert for the address
// names exactly the owner and the claimer.
func duplicateEvidenceFindings(phase string, stored []*alerts.Alert, targets duplicateTargets) []string {
	want := []string{targets.OwnerMAC, targets.ClaimerMAC}
	slices.Sort(want)
	for _, alert := range stored {
		if alert.Rule != alerts.RuleIPDuplicate || alert.Source != targets.Address {
			continue
		}
		var evidence alerts.IPDuplicateEvidence
		if err := json.Unmarshal([]byte(alert.Metadata), &evidence); err != nil {
			return []string{fmt.Sprintf("%s evidence: %v", phase, err)}
		}
		if !slices.Equal(evidence.MACs, want) {
			return []string{fmt.Sprintf("%s evidence: %s is claimed by %v, want %v",
				phase, targets.Address, evidence.MACs, want)}
		}
	}
	return nil
}

// rogueEvidenceFindings checks the interface's dhcp.rogue_server alert lists
// exactly the rogue servers expected, never the authorized one.
func rogueEvidenceFindings(phase string, stored []*alerts.Alert, iface string, rogues []string) []string {
	for _, alert := range stored {
		if alert.Rule != alerts.RuleDHCPRogueServer || alert.Source != iface {
			continue
		}
		var evidence alerts.DHCPRogueServerEvidence
		if err := json.Unmarshal([]byte(alert.Metadata), &evidence); err != nil {
			return []string{fmt.Sprintf("%s evidence: %v", phase, err)}
		}
		listed := make([]string, 0, len(evidence.Servers))
		for _, server := range evidence.Servers {
			listed = append(listed, server.IP)
		}
		if !slices.Equal(listed, rogues) || evidence.Total != len(rogues) {
			return []string{fmt.Sprintf("%s evidence: %s lists %v of %d rogue servers, want %v",
				phase, iface, listed, evidence.Total, rogues)}
		}
	}
	return nil
}
