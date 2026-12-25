//go:build niacacceptance

// Built only by scripts/snmp-acceptance-niac.sh, which starts the simulation
// this needs, in the same way as the SNMP pack acceptance
// (internal/polling/snmp/orchestrator/pack_acceptance_niac_test.go).

package autotest_test

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/autotest"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/dhcp"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/dns"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/gateway"
	"github.com/MustardSeedNetworks/seed/internal/netif"
	"github.com/MustardSeedNetworks/seed/internal/probe"
	"github.com/MustardSeedNetworks/seed/internal/probe/checkers"
)

// probeFaultGrace is how long after a phase is due the leg polls: NIAC
// applies a timeline phase on its next tick, not on the instant.
const probeFaultGrace = 3 * time.Second

// checkTimeout bounds one check. A DNS lookup through a silenced resolver
// takes the resolver's full timeout per lookup, and the DNS test makes
// several.
const checkTimeout = 15 * time.Second

// leaseWait is how long the host's DHCP client gets to lease an address, and
// leasePoll how often the leg looks for the lease. A healthy server leases in
// a second or two; the wait leaves the DHCP page's own test room inside the
// check timeout.
const (
	leaseWait = 8 * time.Second
	leasePoll = 200 * time.Millisecond
)

// probeTargets is what scripts/snmp-acceptance-niac.sh hands the leg.
type probeTargets struct {
	Scenario      string      `json:"scenario"`
	DHCPInterface string      `json:"dhcpInterface"`
	DNSServer     string      `json:"dnsServer"`
	Hostname      string      `json:"hostname"`
	HTTPURL       string      `json:"httpUrl"`
	Gateway       string      `json:"gateway"`
	Slots         []faultSlot `json:"slots"`
}

// faultSlot is one fault's window, in seconds after the simulation started:
// the baseline poll, the fault and its clear.
type faultSlot struct {
	Fault    string `json:"fault"`
	StartSec int    `json:"startSec"`
	FaultSec int    `json:"faultSec"`
	ClearSec int    `json:"clearSec"`
}

// poller reads every seed check that must see one fault.
type poller func(ctx context.Context) map[string]checkReading

// TestNIACProbeDHCPFault is seed's consumer check for NIAC's dhcp_no_offer
// fault. Seed's DHCP checks on Linux read the lease the host's DHCP client
// holds; only the lease test, finding none, runs a one-shot exchange of its
// own. So this test plays the host's
// client the way ifupdown runs it, writing the lease where seed reads it, and
// acquires afresh before every poll, as a probe plugged into the port would.
// With no offer there is no lease: the AutoTest DHCP stage must fail with
// noAddress and the DHCP page's lease test with an error, and both must pass
// again once the fault clears. It needs root for the DHCP client, so the
// harness runs it privileged, in a mount namespace of its own.
func TestNIACProbeDHCPFault(t *testing.T) {
	targets, started := probeInputs(t)
	if targets.DHCPInterface == "" {
		t.Fatal("the harness names no DHCP client interface; the DHCP check would assert nothing")
	}
	if _, err := exec.LookPath("dhclient"); err != nil {
		t.Fatal("dhclient is not on PATH; the DHCP check would assert nothing")
	}
	manager, err := netif.NewManager("")
	if err != nil {
		t.Fatalf("interface manager: %v", err)
	}
	readLink := func(iface string) (*netif.LinkStatus, error) {
		if refreshErr := manager.RefreshInterfaces(); refreshErr != nil {
			return nil, refreshErr
		}
		return manager.GetLinkStatus(iface)
	}
	iface := targets.DHCPInterface
	stage := autotest.DHCPStage(readLink, dhcp.CurrentLease)
	runFaultSlots(t, targets, started, map[string]poller{
		"dhcp_no_offer": func(ctx context.Context) map[string]checkReading {
			if acquireErr := acquireLease(ctx, iface); acquireErr != nil {
				t.Logf("host DHCP client on %s: %v", iface, acquireErr)
			}
			return map[string]checkReading{
				checkDHCPStage: stageReading(stage.Run(ctx, iface, autotest.Spec{})),
				checkDHCPLease: leaseReading(dhcp.NewTester(iface).Test(ctx)),
			}
		},
	})
}

// TestNIACProbeFaults is seed's consumer check for NIAC's other probe-type
// faults, each on the check that tests that service: dns_nxdomain and
// dns_timeout on the AutoTest DNS stage, captive_portal on an HTTP probe of
// the connectivity check the portal intercepts, and latency on the AutoTest
// gateway stage. Each must pass before its fault, report it with a reason
// while it is active, and pass again once it clears. Seed has no captive
// portal detector of its own; the HTTP probe is what sees one.
func TestNIACProbeFaults(t *testing.T) {
	targets, started := probeInputs(t)
	if targets.DNSServer == "" || targets.Hostname == "" || targets.HTTPURL == "" || targets.Gateway == "" {
		t.Fatal("the harness names no resolver, hostname, URL or gateway; the checks would assert nothing")
	}
	dnsStage := autotest.DNSStage(func(ctx context.Context) *dns.TestResult {
		return dns.NewTester(targets.DNSServer, targets.Hostname, dns.DefaultThresholds()).Test(ctx)
	})
	gatewayStage := autotest.GatewayStage(func(ctx context.Context) *gateway.PingStats {
		tester := gateway.NewTester(gateway.DefaultThresholds())
		defer tester.Close()
		tester.SetGateway(targets.Gateway)
		return tester.Test(ctx)
	})
	engine := probe.NewEngine(slog.New(slog.DiscardHandler))
	engine.RegisterChecker(checkers.NewHTTPChecker(func(stored string) (string, error) { return stored, nil }))
	portalCheck := probe.Probe{
		ID: "niac-connectivity-check", Kind: probe.KindHTTP, DisplayName: "Connectivity check",
		Target: targets.HTTPURL, Params: json.RawMessage(`{"expect_status":[204]}`), Enabled: true,
	}
	dnsPoll := func(ctx context.Context) map[string]checkReading {
		return map[string]checkReading{checkDNSStage: stageReading(dnsStage.Run(ctx, "", autotest.Spec{}))}
	}
	runFaultSlots(t, targets, started, map[string]poller{
		"dns_nxdomain": dnsPoll,
		"dns_timeout":  dnsPoll,
		"captive_portal": func(ctx context.Context) map[string]checkReading {
			return map[string]checkReading{checkHTTPProbe: probeReading(engine.RunDefinition(ctx, portalCheck))}
		},
		"latency": func(ctx context.Context) map[string]checkReading {
			return map[string]checkReading{checkGatewayStage: stageReading(gatewayStage.Run(ctx, "", autotest.Spec{}))}
		},
	})
}

// probeInputs reads what scripts/snmp-acceptance-niac.sh hands the leg.
func probeInputs(t *testing.T) (probeTargets, time.Time) {
	t.Helper()
	path := os.Getenv("SEED_NIAC_PROBE_TARGETS")
	unix, err := strconv.ParseInt(os.Getenv("SEED_NIAC_PROBE_STARTED"), 10, 64)
	if path == "" || err != nil {
		t.Fatal("SEED_NIAC_PROBE_TARGETS or SEED_NIAC_PROBE_STARTED is unset; run scripts/snmp-acceptance-niac.sh")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read targets: %v", err)
	}
	var targets probeTargets
	if err = json.Unmarshal(data, &targets); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return targets, time.Unix(unix, 0)
}

// runFaultSlots walks the harness's fault windows in order and polls the ones
// this test has checks for: before the fault, while it is active and after it
// clears. Every poll must end before the next phase is due.
func runFaultSlots(t *testing.T, targets probeTargets, started time.Time, polls map[string]poller) {
	t.Helper()
	at := func(seconds int) time.Time { return started.Add(time.Duration(seconds) * time.Second) }
	var findings []string
	asserted := 0
	for _, slot := range targets.Slots {
		poll, ok := polls[slot.Fault]
		if !ok {
			continue
		}
		checks := checksFor(slot.Fault)
		if len(checks) == 0 {
			t.Fatalf("no seed check is named for %s; the slot would assert nothing", slot.Fault)
		}
		asserted++
		read := func(phase string) map[string]checkReading {
			ctx, cancel := context.WithTimeout(t.Context(), checkTimeout)
			defer cancel()
			readings := poll(ctx)
			for _, c := range checks {
				t.Logf("%s %s: %s %s", slot.Fault, phase, c.Check, readings[c.Check])
			}
			return readings
		}

		awaitProbePhase(t, at(slot.StartSec), at(slot.StartSec), "previous", slot.Fault)
		baseline := read("baseline")
		awaitProbePhase(t, at(slot.FaultSec), at(slot.FaultSec).Add(probeFaultGrace), "baseline", slot.Fault)
		faulted := read("faulted")
		awaitProbePhase(t, at(slot.ClearSec), at(slot.ClearSec).Add(probeFaultGrace), "faulted", slot.Fault)
		cleared := read("cleared")
		for _, c := range checks {
			findings = append(findings, faultFindings(c, baseline, faulted, cleared)...)
		}
	}
	if asserted == 0 {
		t.Fatalf("the harness schedules none of %d faults this test checks; it would assert nothing", len(polls))
	}
	for _, finding := range findings {
		t.Errorf("%s: %s", targets.Scenario, finding)
	}
	t.Logf("%s: %d faults: %d findings", targets.Scenario, asserted, len(findings))
}

// awaitProbePhase checks the poll just taken ended before the next phase is
// due, then sleeps until. The first slot's "previous" poll is the harness
// starting the test, which must be in time too.
func awaitProbePhase(t *testing.T, next, until time.Time, phase, fault string) {
	t.Helper()
	if !time.Now().Before(next) {
		t.Fatalf("%s: the %s poll ended %s after the next phase was due; space the phases further apart",
			fault, phase, time.Since(next).Round(time.Second))
	}
	t.Logf("%s: %s poll done %s before the next phase was due", fault, phase, time.Until(next).Round(time.Second))
	time.Sleep(time.Until(until))
}

// acquireLease runs the host's DHCP client once on iface, the way the host's
// own network scripts run it, so the lease lands at the path seed reads:
// Debian's /var/lib/dhcp, else Fedora's /var/lib/dhclient. Its pid file goes
// in /run, which the harness masks; both are places a confined dhclient may
// write. The previous lease is
// dropped first: the poll asks whether a client can get one now. The client
// runs in the foreground and configures nothing; once its lease is written,
// or after leaseWait, it is killed outright, so no daemon outlives the poll to
// write the file again (a daemonised client stopped with -x left the lease
// back in place while the fault was active).
func acquireLease(ctx context.Context, iface string) error {
	lease := "/var/lib/dhcp/dhclient." + iface + ".leases"
	if _, err := os.Stat("/var/lib/dhcp"); err != nil {
		lease = "/var/lib/dhclient/dhclient-" + iface + ".leases"
	}
	if err := os.Remove(lease); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("drop the previous lease: %w", err)
	}
	var out strings.Builder
	client := exec.CommandContext(ctx, "dhclient", "-d", "-v", "-sf", "/bin/true",
		"-lf", lease, "-pf", "/run/dhclient-seed-harness-"+iface+".pid", iface)
	client.Stdout, client.Stderr = &out, &out
	if err := client.Start(); err != nil {
		return err
	}
	defer func() {
		_ = client.Process.Kill()
		_ = client.Wait()
	}()
	for deadline := time.Now().Add(leaseWait); time.Now().Before(deadline); time.Sleep(leasePoll) {
		if leaseWritten(lease) {
			return nil
		}
	}
	return fmt.Errorf("no lease within %s: %s", leaseWait, lastLine(out.String()))
}

// leaseWritten reports whether dhclient has finished writing a lease: an
// address and the brace that closes its block.
func leaseWritten(path string) bool {
	data, err := os.ReadFile(path)
	content := strings.TrimSpace(string(data))
	return err == nil && strings.Contains(content, "fixed-address") && strings.HasSuffix(content, "}")
}

func lastLine(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	return lines[len(lines)-1]
}
