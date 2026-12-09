package autotest_test

import (
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/autotest"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/dhcp"
	"github.com/MustardSeedNetworks/seed/internal/probe"
)

func TestFaultFindings(t *testing.T) {
	pass := checkReading{Outcome: autotest.OutcomePass, Reason: "ok"}
	nxdomain := faultCheck{
		"dns_nxdomain", checkDNSStage,
		faultedWant{autotest.OutcomeFail, string(autotest.ReasonNoAnswer), "no such host"},
	}
	answered := checkReading{
		Outcome: autotest.OutcomeFail, Reason: "noAnswer",
		Message: "lookup portal-check.probe.example on 10.254.210.2:53: no such host",
	}
	tests := []struct {
		name                       string
		baseline, faulted, cleared map[string]checkReading
		want                       []string // a substring each finding must carry, in order
	}{
		{
			name:     "reported with its reason and cleared",
			baseline: map[string]checkReading{checkDNSStage: pass},
			faulted:  map[string]checkReading{checkDNSStage: answered},
			cleared:  map[string]checkReading{checkDNSStage: pass},
		},
		{
			name:     "failing before the fault",
			baseline: map[string]checkReading{checkDNSStage: answered},
			faulted:  map[string]checkReading{checkDNSStage: answered},
			cleared:  map[string]checkReading{checkDNSStage: pass},
			want:     []string{"would assert nothing"},
		},
		{
			name:     "passing while faulted",
			baseline: map[string]checkReading{checkDNSStage: pass},
			faulted:  map[string]checkReading{checkDNSStage: pass},
			cleared:  map[string]checkReading{checkDNSStage: pass},
			want:     []string{"went unreported"},
		},
		{
			name:     "failing with no reason",
			baseline: map[string]checkReading{checkDNSStage: pass},
			faulted:  map[string]checkReading{checkDNSStage: {Outcome: autotest.OutcomeFail}},
			cleared:  map[string]checkReading{checkDNSStage: pass},
			want:     []string{"gave no reason"},
		},
		{
			name:     "failing for another reason",
			baseline: map[string]checkReading{checkDNSStage: pass},
			faulted:  map[string]checkReading{checkDNSStage: {Outcome: autotest.OutcomeFail, Reason: "noResolvers"}},
			cleared:  map[string]checkReading{checkDNSStage: pass},
			want:     []string{"want fail noAnswer"},
		},
		{
			name:     "warning where it must fail",
			baseline: map[string]checkReading{checkDNSStage: pass},
			faulted: map[string]checkReading{
				checkDNSStage: {Outcome: autotest.OutcomeWarn, Reason: "noAnswer", Message: "no such host"},
			},
			cleared: map[string]checkReading{checkDNSStage: pass},
			want:    []string{"want fail noAnswer"},
		},
		{
			name:     "a timeout where NXDOMAIN was served",
			baseline: map[string]checkReading{checkDNSStage: pass},
			faulted: map[string]checkReading{checkDNSStage: {
				Outcome: autotest.OutcomeFail, Reason: "noAnswer",
				Message: "lookup portal-check.probe.example: i/o timeout",
			}},
			cleared: map[string]checkReading{checkDNSStage: pass},
			want:    []string{`does not say "no such host"`},
		},
		{
			name:     "still failing after the clear",
			baseline: map[string]checkReading{checkDNSStage: pass},
			faulted:  map[string]checkReading{checkDNSStage: answered},
			cleared:  map[string]checkReading{checkDNSStage: answered},
			want:     []string{"did not pass again"},
		},
		{
			name: "no readings at all",
			want: []string{"before the fault", "while faulted", "after the clear"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := faultFindings(nxdomain, tt.baseline, tt.faulted, tt.cleared)
			if len(got) != len(tt.want) {
				t.Fatalf("findings = %q, want %d carrying %q", got, len(tt.want), tt.want)
			}
			for i, finding := range got {
				if !strings.Contains(finding, tt.want[i]) {
					t.Errorf("finding %d = %q, want it to carry %q", i, finding, tt.want[i])
				}
			}
		})
	}
}

func TestFaultFindingsAcceptsAnyReasonWhenUnnamed(t *testing.T) {
	portal := checksFor("captive_portal")
	if len(portal) != 1 {
		t.Fatalf("captive_portal has %d checks, want 1", len(portal))
	}
	pass := map[string]checkReading{checkHTTPProbe: {Outcome: autotest.OutcomePass}}
	faulted := map[string]checkReading{checkHTTPProbe: probeReading(probe.Result{Error: "status 302"})}
	if got := faultFindings(portal[0], pass, faulted, pass); len(got) != 0 {
		t.Errorf("findings = %q, want none", got)
	}
}

func TestProbeFaultChecksCoverEveryFault(t *testing.T) {
	for _, fault := range []string{"captive_portal", "dhcp_no_offer", "dns_nxdomain", "dns_timeout", "latency"} {
		if len(checksFor(fault)) == 0 {
			t.Errorf("no seed check asserts %s", fault)
		}
	}
	for _, c := range probeFaultChecks() {
		if c.Want.Outcome == autotest.OutcomePass {
			t.Errorf("%s on %s wants a pass while faulted", c.Fault, c.Check)
		}
	}
}

func TestReadings(t *testing.T) {
	tests := []struct {
		name string
		got  checkReading
		want checkReading
	}{
		{
			name: "stage",
			got: stageReading(autotest.StageReport{
				Outcome: autotest.OutcomeWarn,
				Reason:  autotest.ReasonSlow,
				Readings: []autotest.Reading{
					{Label: "gateway", Value: "10.254.210.1"},
					{Label: "avgMs", Value: "501.2"},
				},
			}),
			want: checkReading{
				Outcome: autotest.OutcomeWarn,
				Reason:  "slow",
				Detail:  "gateway=10.254.210.1 avgMs=501.2",
			},
		},
		{
			name: "probe passing",
			got:  probeReading(probe.Result{Success: true, LatencyMs: 2}),
			want: checkReading{Outcome: autotest.OutcomePass, Detail: "latency_ms=2"},
		},
		{
			name: "probe failing",
			got:  probeReading(probe.Result{Error: "status 302"}),
			want: checkReading{Outcome: autotest.OutcomeFail, Message: "status 302", Detail: "latency_ms=0"},
		},
		{
			name: "lease warning",
			got:  leaseReading(&dhcp.TestResult{Status: dhcp.StatusWarning, OfferedIP: "10.254.210.100"}),
			want: checkReading{
				Outcome: autotest.OutcomeWarn,
				Reason:  "warning",
				Detail:  "server= address=10.254.210.100",
			},
		},
		{
			name: "lease error",
			got:  leaseReading(&dhcp.TestResult{Status: dhcp.StatusError, Error: "no lease file found"}),
			want: checkReading{
				Outcome: autotest.OutcomeFail, Reason: "error", Message: "no lease file found",
				Detail: "server= address=",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("reading = %+v, want %+v", tt.got, tt.want)
			}
		})
	}
	if got := (checkReading{Outcome: autotest.OutcomeFail, Reason: "noAnswer", Message: "x", Detail: "y"}).String(); got != "fail noAnswer (x) [y]" {
		t.Errorf("String() = %q", got)
	}
}
