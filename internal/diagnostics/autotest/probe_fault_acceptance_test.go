package autotest_test

// The verdict half of the probe-fault acceptance (probe_fault_acceptance_niac_test.go):
// owner decision 2026-12-09, NIAC's probe-type faults are test results, not
// alerts. It is untagged so its unit tests run in every build; the half that
// needs the simulation is built only by scripts/snmp-acceptance-niac.sh.

import (
	"fmt"
	"strings"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/autotest"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/dhcp"
	"github.com/MustardSeedNetworks/seed/internal/probe"
)

// The seed checks the leg reads, named as the findings name them.
const (
	checkDHCPStage    = "AutoTest DHCP stage"
	checkDHCPLease    = "DHCP lease test"
	checkDNSStage     = "AutoTest DNS stage"
	checkHTTPProbe    = "HTTP probe"
	checkGatewayStage = "AutoTest gateway stage"
)

// checkReading is one answer from a seed check, in the terms the product
// reports it: an outcome, the reason code behind it and the check's own text.
type checkReading struct {
	Outcome autotest.Outcome
	Reason  string
	Message string
	// Detail is what else the check read; it is logged, never judged.
	Detail string
}

func (r checkReading) String() string {
	s := string(r.Outcome)
	if r.Reason != "" {
		s += " " + r.Reason
	}
	if r.Message != "" {
		s += " (" + r.Message + ")"
	}
	if r.Detail != "" {
		s += " [" + r.Detail + "]"
	}
	return s
}

// stageReading reads an AutoTest stage report.
func stageReading(r autotest.StageReport) checkReading {
	details := make([]string, 0, len(r.Readings))
	for _, d := range r.Readings {
		details = append(details, d.Label+"="+d.Value)
	}
	return checkReading{
		Outcome: r.Outcome, Reason: string(r.Reason), Message: r.Message,
		Detail: strings.Join(details, " "),
	}
}

// probeReading reads a probe engine result, which has no outcome code of its
// own: a probe passes or fails, and its error is the reason.
func probeReading(r probe.Result) checkReading {
	outcome := autotest.OutcomeFail
	if r.Success {
		outcome = autotest.OutcomePass
	}
	return checkReading{Outcome: outcome, Message: r.Error, Detail: fmt.Sprintf("latency_ms=%.0f", r.LatencyMs)}
}

// leaseReading reads the DHCP page's lease test, graded the way the page
// grades it.
func leaseReading(r *dhcp.TestResult) checkReading {
	var outcome autotest.Outcome
	switch r.Status {
	case dhcp.StatusSuccess:
		outcome = autotest.OutcomePass
	case dhcp.StatusWarning:
		outcome = autotest.OutcomeWarn
	case dhcp.StatusError, dhcp.StatusUnknown:
		outcome = autotest.OutcomeFail
	}
	return checkReading{
		Outcome: outcome, Reason: string(r.Status), Message: r.Error,
		Detail: fmt.Sprintf("server=%s address=%s", r.ServerIP, r.OfferedIP),
	}
}

// faultedWant is how a check must report its fault while it is active. An
// empty Reason or MessageHas accepts any, but a check that does not pass
// must always say why.
type faultedWant struct {
	Outcome    autotest.Outcome
	Reason     string
	MessageHas string
}

// faultCheck ties one NIAC fault to a seed check that must see it.
type faultCheck struct {
	Fault string
	Check string
	Want  faultedWant
}

// probeFaultChecks returns what the leg asserts. The DHCP checks read the lease
// the host's DHCP client holds, so with no offer there is no lease and no
// address. Both DNS faults fail the lookup; the text tells them apart. NIAC's
// portal answers the connectivity check with a redirect, which the HTTP probe
// does not follow. A slow gateway is a warning in AutoTest, not a failure:
// it still answers.
func probeFaultChecks() []faultCheck {
	return []faultCheck{
		{"dhcp_no_offer", checkDHCPStage, faultedWant{autotest.OutcomeFail, string(autotest.ReasonNoAddress), ""}},
		{"dhcp_no_offer", checkDHCPLease, faultedWant{autotest.OutcomeFail, string(dhcp.StatusError), ""}},
		{
			"dns_nxdomain",
			checkDNSStage,
			faultedWant{autotest.OutcomeFail, string(autotest.ReasonNoAnswer), "no such host"},
		},
		{"dns_timeout", checkDNSStage, faultedWant{autotest.OutcomeFail, string(autotest.ReasonNoAnswer), "timeout"}},
		{"captive_portal", checkHTTPProbe, faultedWant{autotest.OutcomeFail, "", "status 302"}},
		{"latency", checkGatewayStage, faultedWant{autotest.OutcomeWarn, string(autotest.ReasonSlow), ""}},
	}
}

// checksFor returns the checks that must see fault.
func checksFor(fault string) []faultCheck {
	var out []faultCheck
	for _, c := range probeFaultChecks() {
		if c.Fault == fault {
			out = append(out, c)
		}
	}
	return out
}

// faultFindings judges one check through its fault: it must pass before the
// fault, report the fault with a reason while it is active, and pass again
// once it clears. A reading missing from a phase is a finding of its own.
func faultFindings(c faultCheck, baseline, faulted, cleared map[string]checkReading) []string {
	var findings []string
	before, ok := baseline[c.Check]
	switch {
	case !ok:
		findings = append(findings, fmt.Sprintf("%s: no %s reading before the fault", c.Fault, c.Check))
	case before.Outcome != autotest.OutcomePass:
		findings = append(findings, fmt.Sprintf("%s: %s read %s before the fault; the fault check would assert nothing",
			c.Fault, c.Check, before))
	}

	during, ok := faulted[c.Check]
	switch {
	case !ok:
		findings = append(findings, fmt.Sprintf("%s: no %s reading while faulted", c.Fault, c.Check))
	case during.Outcome == autotest.OutcomePass:
		findings = append(findings, fmt.Sprintf("%s: %s read %s while faulted; the fault went unreported",
			c.Fault, c.Check, during))
	case during.Reason == "" && during.Message == "":
		findings = append(findings, fmt.Sprintf("%s: %s read %s while faulted and gave no reason",
			c.Fault, c.Check, during))
	case during.Outcome != c.Want.Outcome || (c.Want.Reason != "" && during.Reason != c.Want.Reason):
		findings = append(findings, fmt.Sprintf("%s: %s read %s while faulted, want %s %s",
			c.Fault, c.Check, during, c.Want.Outcome, c.Want.Reason))
	case !strings.Contains(during.Message, c.Want.MessageHas):
		findings = append(findings, fmt.Sprintf("%s: %s read %s while faulted; its reason does not say %q",
			c.Fault, c.Check, during, c.Want.MessageHas))
	}

	after, ok := cleared[c.Check]
	switch {
	case !ok:
		findings = append(findings, fmt.Sprintf("%s: no %s reading after the clear", c.Fault, c.Check))
	case after.Outcome != autotest.OutcomePass:
		findings = append(findings, fmt.Sprintf("%s: %s read %s after the clear; it did not pass again",
			c.Fault, c.Check, after))
	}
	return findings
}
