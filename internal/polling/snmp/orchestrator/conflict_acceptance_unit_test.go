package orchestrator_test

import (
	"slices"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
)

// The rogue leg's servers as the harness writes them.
const (
	fixtureAuthorized = "10.254.211.2"
	fixtureRogue      = "10.254.211.3"
)

// duplicateFixture is the duplicate-IP leg's targets as the harness writes them.
func duplicateFixture() duplicateTargets {
	return duplicateTargets{Address: "10.254.210.10", OwnerMAC: "02:00:00:00:C1:10", ClaimerMAC: "02:00:00:00:C1:20"}
}

func storedAlert(rule, source string, resolved bool, metadata string) *alerts.Alert {
	return &alerts.Alert{Rule: rule, Source: source, Resolved: resolved, Title: rule + " " + source, Metadata: metadata}
}

func TestConditionFindings(t *testing.T) {
	t.Parallel()
	fixture := duplicateFixture()
	dupOpen := expectedCondition{Rule: alerts.RuleIPDuplicate, Source: fixture.Address}
	dupResolved := expectedCondition{Rule: alerts.RuleIPDuplicate, Source: fixture.Address, Resolved: true}
	rogueOpen := expectedCondition{Rule: alerts.RuleDHCPRogueServer, Source: fixtureRogue}
	tests := []struct {
		name   string
		stored []*alerts.Alert
		want   []expectedCondition
		found  []string
	}{
		{name: "quiet baseline", stored: nil, want: nil},
		{
			name:   "the duplicate raised once",
			stored: []*alerts.Alert{storedAlert(alerts.RuleIPDuplicate, fixture.Address, false, "")},
			want:   []expectedCondition{dupOpen},
		},
		{
			name:   "no alert for the fault",
			stored: nil,
			want:   []expectedCondition{dupOpen},
			found:  []string{"duplicate alerts: no ip.duplicate for 10.254.210.10 open"},
		},
		{
			name: "raised twice",
			stored: []*alerts.Alert{
				storedAlert(alerts.RuleIPDuplicate, fixture.Address, false, ""),
				storedAlert(alerts.RuleIPDuplicate, fixture.Address, false, ""),
			},
			want:  []expectedCondition{dupOpen},
			found: []string{"duplicate alerts: ip.duplicate for 10.254.210.10 raised 2 times, want once"},
		},
		{
			name:   "still open after the clear",
			stored: []*alerts.Alert{storedAlert(alerts.RuleIPDuplicate, fixture.Address, false, "")},
			want:   []expectedCondition{dupResolved},
			found:  []string{"duplicate alerts: want ip.duplicate for 10.254.210.10 resolved, it is not"},
		},
		{
			name: "the authorized server alerted",
			stored: []*alerts.Alert{
				storedAlert(alerts.RuleIPDuplicate, fixture.Address, true, ""),
				storedAlert(alerts.RuleDHCPRogueServer, fixtureRogue, false, ""),
				storedAlert(alerts.RuleDHCPRogueServer, fixtureAuthorized, false, ""),
			},
			want: []expectedCondition{dupResolved, rogueOpen},
			found: []string{"duplicate alerts: dhcp.rogue_server on 10.254.211.2 " +
				"(\"dhcp.rogue_server 10.254.211.2\"), which no active fault explains"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := conditionFindings("duplicate", tt.stored, tt.want)
			if !slices.Equal(got, tt.found) {
				t.Fatalf("findings = %q, want %q", got, tt.found)
			}
		})
	}
}

func TestDuplicateEvidenceFindings(t *testing.T) {
	t.Parallel()
	fixture := duplicateFixture()
	both := `{"address":"10.254.210.10","macs":["02:00:00:00:C1:10","02:00:00:00:C1:20"]}`
	one := `{"address":"10.254.210.10","macs":["02:00:00:00:C1:10","02:00:00:00:C1:99"]}`
	if got := duplicateEvidenceFindings("duplicate", []*alerts.Alert{
		storedAlert(alerts.RuleIPDuplicate, fixture.Address, false, both),
	}, fixture); got != nil {
		t.Fatalf("owner and claimer named: findings %q", got)
	}
	got := duplicateEvidenceFindings("duplicate", []*alerts.Alert{
		storedAlert(alerts.RuleIPDuplicate, fixture.Address, false, one),
	}, fixture)
	want := []string{"duplicate evidence: 10.254.210.10 is claimed by [02:00:00:00:C1:10 02:00:00:00:C1:99], " +
		"want [02:00:00:00:C1:10 02:00:00:00:C1:20]"}
	if !slices.Equal(got, want) {
		t.Fatalf("findings = %q, want %q", got, want)
	}
}

func TestRogueEvidenceFindings(t *testing.T) {
	t.Parallel()
	rogue := `{"interface":"sap1.200","servers":[{"ip":"10.254.211.3","offers":2}],"total":1}`
	both := `{"interface":"sap1","servers":[{"ip":"10.254.211.2"},{"ip":"10.254.211.3"}],"total":2}`
	if got := rogueEvidenceFindings("rogue offering", []*alerts.Alert{
		storedAlert(alerts.RuleDHCPRogueServer, "sap1.200", false, rogue),
	}, "sap1.200", []string{fixtureRogue}); got != nil {
		t.Fatalf("the rogue alone listed: findings %q", got)
	}
	got := rogueEvidenceFindings("rogue offering", []*alerts.Alert{
		storedAlert(alerts.RuleDHCPRogueServer, "sap1", false, both),
	}, "sap1", []string{fixtureRogue})
	want := []string{"rogue offering evidence: sap1 lists [10.254.211.2 10.254.211.3] of 2 rogue servers, " +
		"want [10.254.211.3]"}
	if !slices.Equal(got, want) {
		t.Fatalf("findings = %q, want %q", got, want)
	}
}
