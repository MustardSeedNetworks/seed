package orchestrator_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/dhcp"
	dhcpanomaly "github.com/MustardSeedNetworks/seed/internal/dhcp/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	discoveryanomaly "github.com/MustardSeedNetworks/seed/internal/discovery/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/protocols/snmp"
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

// maskFixture is the bad-mask leg's targets as the harness writes them for
// NIAC's resource-pressure servers.
func maskFixture() maskTargets {
	return maskTargets{
		Agents: []packAgent{
			{Name: "DEMO-APP01", Address: "10.254.200.11"},
			{Name: "DEMO-APP02", Address: "10.254.200.12"},
			{Name: "DEMO-APP03", Address: "10.254.200.13"},
		},
		Device: "DEMO-APP01", Address: "10.254.200.11", PrefixBits: 16, NetworkBits: 24,
	}
}

// maskDevices is what discovery reads from the fixture's servers: each serves
// its address in IP-MIB and its connected route, the faulted one with prefix
// bits instead of the network's.
func maskDevices(fixture maskTargets, bits int) []*discovery.DiscoveredDevice {
	devices := make([]*discovery.DiscoveredDevice, 0, len(fixture.Agents))
	for i, agent := range fixture.Agents {
		prefix := fixture.NetworkBits
		if agent.Address == fixture.Address {
			prefix = bits
		}
		devices = append(devices, &discovery.DiscoveredDevice{
			IP: agent.Address, MAC: fmt.Sprintf("02:00:00:00:AB:%02X", i+1),
			SNMPData: &discovery.SNMPFullData{
				System:      &snmp.SystemInfo{SysName: agent.Name},
				IPAddresses: []discovery.SNMPIPAddress{{Address: agent.Address, Prefix: prefix, IfIndex: 1}},
				Routing:     []discovery.SNMPRoute{{Destination: "10.254.200.0", Prefix: prefix, IfIndex: 1}},
			},
		})
	}
	return devices
}

func storedAlert(rule, source string, resolved bool, metadata string) *alerts.Alert {
	return &alerts.Alert{Rule: rule, Source: source, Resolved: resolved, Title: rule + " " + source, Metadata: metadata}
}

func TestConditionFindings(t *testing.T) {
	t.Parallel()
	fixture := duplicateFixture()
	dupOpen := expectedCondition{Rule: discoveryanomaly.DefDuplicateIP, Source: fixture.Address}
	dupResolved := expectedCondition{Rule: discoveryanomaly.DefDuplicateIP, Source: fixture.Address, Resolved: true}
	rogueOpen := expectedCondition{Rule: dhcpanomaly.DefRogueServer, Source: fixtureRogue}
	tests := []struct {
		name   string
		stored []*alerts.Alert
		want   []expectedCondition
		found  []string
	}{
		{name: "quiet baseline", stored: nil, want: nil},
		{
			name:   "the duplicate raised once",
			stored: []*alerts.Alert{storedAlert(discoveryanomaly.DefDuplicateIP, fixture.Address, false, "")},
			want:   []expectedCondition{dupOpen},
		},
		{
			name:   "no alert for the fault",
			stored: nil,
			want:   []expectedCondition{dupOpen},
			found:  []string{"duplicate alerts: no wired-duplicate-ip for 10.254.210.10 open"},
		},
		{
			name: "raised twice",
			stored: []*alerts.Alert{
				storedAlert(discoveryanomaly.DefDuplicateIP, fixture.Address, false, ""),
				storedAlert(discoveryanomaly.DefDuplicateIP, fixture.Address, false, ""),
			},
			want:  []expectedCondition{dupOpen},
			found: []string{"duplicate alerts: wired-duplicate-ip for 10.254.210.10 raised 2 times, want once"},
		},
		{
			name:   "still open after the clear",
			stored: []*alerts.Alert{storedAlert(discoveryanomaly.DefDuplicateIP, fixture.Address, false, "")},
			want:   []expectedCondition{dupResolved},
			found:  []string{"duplicate alerts: want wired-duplicate-ip for 10.254.210.10 resolved, it is not"},
		},
		{
			name: "the authorized server alerted",
			stored: []*alerts.Alert{
				storedAlert(discoveryanomaly.DefDuplicateIP, fixture.Address, true, ""),
				storedAlert(dhcpanomaly.DefRogueServer, fixtureRogue, false, ""),
				storedAlert(dhcpanomaly.DefRogueServer, fixtureAuthorized, false, ""),
			},
			want: []expectedCondition{dupResolved, rogueOpen},
			found: []string{"duplicate alerts: wired-rogue-dhcp-server on 10.254.211.2 " +
				"(\"wired-rogue-dhcp-server 10.254.211.2\"), which no active fault explains"},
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
	both := `{"target":"10.254.210.10","macs":"02:00:00:00:C1:10,02:00:00:00:C1:20"}`
	one := `{"target":"10.254.210.10","macs":"02:00:00:00:C1:10,02:00:00:00:C1:99"}`
	if got := duplicateEvidenceFindings("duplicate", []*alerts.Alert{
		storedAlert(discoveryanomaly.DefDuplicateIP, fixture.Address, false, both),
	}, fixture); got != nil {
		t.Fatalf("owner and claimer named: findings %q", got)
	}
	got := duplicateEvidenceFindings("duplicate", []*alerts.Alert{
		storedAlert(discoveryanomaly.DefDuplicateIP, fixture.Address, false, one),
	}, fixture)
	want := []string{"duplicate evidence: 10.254.210.10 is claimed by [02:00:00:00:C1:10 02:00:00:00:C1:99], " +
		"want [02:00:00:00:C1:10 02:00:00:00:C1:20]"}
	if !slices.Equal(got, want) {
		t.Fatalf("findings = %q, want %q", got, want)
	}
}

func TestMaskEvidenceFindings(t *testing.T) {
	t.Parallel()
	fixture := maskFixture()
	served := `{"target":"10.254.200.11","value":"16","threshold":"24"}`
	other := `{"target":"10.254.200.11","value":"16","threshold":"16"}`
	if got := maskEvidenceFindings("bad mask", []*alerts.Alert{
		storedAlert(discoveryanomaly.DefBadMask, fixture.Address, false, served),
	}, fixture); got != nil {
		t.Fatalf("both prefixes carried: findings %q", got)
	}
	got := maskEvidenceFindings("bad mask", []*alerts.Alert{
		storedAlert(discoveryanomaly.DefBadMask, fixture.Address, false, other),
	}, fixture)
	want := []string{"bad mask evidence: 10.254.200.11 is /16 against /16, want /16 against /24"}
	if !slices.Equal(got, want) {
		t.Fatalf("findings = %q, want %q", got, want)
	}
}

func TestRogueEvidenceFindings(t *testing.T) {
	t.Parallel()
	rogue := `{"target":"sap1.200","servers":"10.254.211.3","total":"1"}`
	both := `{"target":"sap1","servers":"10.254.211.2,10.254.211.3","total":"2"}`
	if got := rogueEvidenceFindings("rogue offering", []*alerts.Alert{
		storedAlert(dhcpanomaly.DefRogueServer, "sap1.200", false, rogue),
	}, "sap1.200", []string{fixtureRogue}); got != nil {
		t.Fatalf("the rogue alone listed: findings %q", got)
	}
	got := rogueEvidenceFindings("rogue offering", []*alerts.Alert{
		storedAlert(dhcpanomaly.DefRogueServer, "sap1", false, both),
	}, "sap1", []string{fixtureRogue})
	want := []string{"rogue offering evidence: sap1 lists [10.254.211.2 10.254.211.3] of 2 rogue servers, " +
		"want [10.254.211.3]"}
	if !slices.Equal(got, want) {
		t.Fatalf("findings = %q, want %q", got, want)
	}
}

func TestAnomalyFindings(t *testing.T) {
	t.Parallel()
	fixture := duplicateFixture()
	duplicate := expectedAnomaly{
		DefKey:  discoveryanomaly.DefDuplicateIP,
		Subject: anomaly.SubjectRef{Kind: anomaly.SubjectAddress, ID: fixture.Address},
	}
	open := func(e expectedAnomaly) anomaly.Anomaly { return anomaly.Anomaly{DefKey: e.DefKey, Subject: e.Subject} }
	stray := expectedAnomaly{
		DefKey:  dhcpanomaly.DefRogueServer,
		Subject: anomaly.SubjectRef{Kind: anomaly.SubjectInterface, ID: "sap1"},
	}
	tests := []struct {
		name   string
		active []anomaly.Anomaly
		want   []expectedAnomaly
		found  []string
	}{
		{name: "quiet", active: nil, want: nil},
		{
			name:   "the duplicate open once",
			active: []anomaly.Anomaly{open(duplicate)},
			want:   []expectedAnomaly{duplicate},
		},
		{
			name:  "not opened",
			want:  []expectedAnomaly{duplicate},
			found: []string{"duplicate anomalies: wired-duplicate-ip on address 10.254.210.10 open 0 times, want once"},
		},
		{
			name:   "still open after the clear",
			active: []anomaly.Anomaly{open(duplicate)},
			found: []string{"duplicate anomalies: wired-duplicate-ip on address 10.254.210.10 open, " +
				"which no active fault explains"},
		},
		{
			name:   "a stray anomaly",
			active: []anomaly.Anomaly{open(duplicate), open(stray)},
			want:   []expectedAnomaly{duplicate},
			found: []string{"duplicate anomalies: wired-rogue-dhcp-server on interface sap1 open, " +
				"which no active fault explains"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := anomalyFindings("duplicate", tt.active, tt.want)
			if !slices.Equal(got, tt.found) {
				t.Fatalf("findings = %q, want %q", got, tt.found)
			}
		})
	}
}

// The live legs' path without the simulator: each detector event goes through
// its producer, the shared Coordinator and a started alert bridge into the
// database, and the verdict helpers find one open anomaly with one alert
// carrying the fault's evidence, then both resolved.
func TestConflictEventsRaiseOneBridgedAlert(t *testing.T) {
	t.Parallel()
	fixture, masks := duplicateFixture(), maskFixture()
	const iface = "sap1.200"
	seen := time.Now().UTC()
	conflict := &discovery.NetworkProblem{
		Category: discovery.ProblemCategoryIPConflict, IPAddress: fixture.Address,
		AffectedMACs: fixture.OwnerMAC + "," + fixture.ClaimerMAC, FirstSeen: seen, LastSeen: seen,
	}
	server := dhcp.RogueServer{
		IP:         fixtureRogue,
		MAC:        "02:00:00:00:C2:30",
		FirstSeen:  seen,
		LastSeen:   seen,
		OfferCount: 1,
	}
	tests := []struct {
		name     string
		defs     []anomaly.Def
		open     expectedAnomaly
		alert    expectedCondition
		start    func(t *testing.T, coord *anomaly.Coordinator) func()
		evidence func(stored []*alerts.Alert) []string
	}{
		{
			name: "duplicate IP",
			defs: discoveryanomaly.Defs(),
			open: expectedAnomaly{
				DefKey:  discoveryanomaly.DefDuplicateIP,
				Subject: anomaly.SubjectRef{Kind: anomaly.SubjectAddress, ID: fixture.Address},
			},
			alert: expectedCondition{Rule: discoveryanomaly.DefDuplicateIP, Source: fixture.Address},
			start: func(t *testing.T, coord *anomaly.Coordinator) func() {
				t.Helper()
				p, err := discoveryanomaly.New(coord, nil)
				if err != nil {
					t.Fatal(err)
				}
				p.OnProblemDetected(conflict)
				p.OnProblemDetected(conflict)
				return func() { p.OnProblemResolved(conflict) }
			},
			evidence: func(stored []*alerts.Alert) []string {
				return duplicateEvidenceFindings("open", stored, fixture)
			},
		},
		{
			name: "bad mask",
			defs: discoveryanomaly.Defs(),
			open: expectedAnomaly{
				DefKey:  discoveryanomaly.DefBadMask,
				Subject: anomaly.SubjectRef{Kind: anomaly.SubjectAddress, ID: masks.Address},
			},
			alert: expectedCondition{Rule: discoveryanomaly.DefBadMask, Source: masks.Address},
			start: func(t *testing.T, coord *anomaly.Coordinator) func() {
				t.Helper()
				p, err := discoveryanomaly.New(coord, nil)
				if err != nil {
					t.Fatal(err)
				}
				problems := discovery.NewProblemDetector()
				problems.AddListener(p)
				scan := func(bits int) {
					if _, scanErr := problems.Scan(t.Context(), maskDevices(masks, bits)); scanErr != nil {
						t.Fatal(scanErr)
					}
				}
				scan(masks.NetworkBits)
				scan(masks.PrefixBits)
				scan(masks.PrefixBits)
				return func() { scan(masks.NetworkBits) }
			},
			evidence: func(stored []*alerts.Alert) []string {
				return maskEvidenceFindings("open", stored, masks)
			},
		},
		{
			name: "rogue DHCP",
			defs: dhcpanomaly.Defs(),
			open: expectedAnomaly{
				DefKey:  dhcpanomaly.DefRogueServer,
				Subject: anomaly.SubjectRef{Kind: anomaly.SubjectInterface, ID: iface},
			},
			alert: expectedCondition{Rule: dhcpanomaly.DefRogueServer, Source: iface},
			start: func(t *testing.T, coord *anomaly.Coordinator) func() {
				t.Helper()
				p, err := dhcpanomaly.New(coord, func() string { return iface }, nil)
				if err != nil {
					t.Fatal(err)
				}
				p.OnRogueDetected(server)
				return func() { p.OnRogueResolved(server) }
			},
			evidence: func(stored []*alerts.Alert) []string {
				return rogueEvidenceFindings("open", stored, iface, []string{fixtureRogue})
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			db := dbtest.Open(t)
			stop := tt.start(t, anomalyPlatform(t, db, tt.defs))
			findings := checkConflicts(t, db, "open", []expectedAnomaly{tt.open}, []expectedCondition{tt.alert})
			findings = append(findings, tt.evidence(storedAlerts(t, db, "open"))...)
			stop()
			resolved := tt.alert
			resolved.Resolved = true
			findings = append(findings, checkConflicts(t, db, "cleared", nil, []expectedCondition{resolved})...)
			for _, finding := range findings {
				t.Error(finding)
			}
		})
	}
}
