//go:build niacacceptance

// Built only by scripts/snmp-acceptance-niac.sh, which starts the scenarios
// these need and runs them as root in the poller's namespace; see
// pack_acceptance_niac_test.go for why they have their own tag.

package orchestrator_test

import (
	"context"
	"math/rand/v2"
	"net"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/alerts/condition"
	"github.com/MustardSeedNetworks/seed/internal/capture"
	"github.com/MustardSeedNetworks/seed/internal/capture/pcap"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/dhcp"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/discovery/enumerate"
)

// rogueTargets is what the harness hands the rogue DHCP leg: the DHCP server
// on seed's known list, the one that is not, and the detector's quiet window.
type rogueTargets struct {
	Interface    string `json:"interface"`
	Authorized   string `json:"authorized"`
	Rogue        string `json:"rogue"`
	QuietSeconds int    `json:"quietSeconds"`
}

// discoverEvery is how often the rogue leg's DHCP client asks for an address.
// Offers are only ever answers, so the rogue detector sees a server only while
// someone asks.
const discoverEvery = 3 * time.Second

// TestNIACDuplicateIP is seed's consumer check for NIAC's duplicate_ip fault.
// It drives seed's discovery sweep, with its ARP conflict probe, and the
// problem detector as seed runs them after every sweep: one ip.duplicate
// alert naming the owner and the claimer while the fault is active, resolved
// once it clears, and nothing else. scripts/snmp-acceptance-niac.sh starts
// the scenario and runs this as root with SEED_NIAC_DUPLICATE_TARGETS,
// SEED_NIAC_DUPLICATE_AT and SEED_NIAC_DUPLICATE_CLEAR_AT set.
func TestNIACDuplicateIP(t *testing.T) {
	requireRoot(t)
	var targets duplicateTargets
	readTargets(t, "SEED_NIAC_DUPLICATE_TARGETS", &targets)
	if targets.Interface == "" || targets.Address == "" || targets.OwnerMAC == "" || targets.ClaimerMAC == "" {
		t.Fatal("the harness names no duplicated address, owner and claimer; the check would assert nothing")
	}
	due := unixTimes(t, "SEED_NIAC_DUPLICATE_AT", "SEED_NIAC_DUPLICATE_CLEAR_AT")
	db := dbtest.Open(t)
	store := db.Alerts()
	problems := discovery.NewProblemDetector()
	problems.AddListener(condition.NewIPDuplicateAlerts(condition.NewTracker(alerts.RuleIPDuplicate, store, store)))
	sweeper := enumerate.NewDeviceDiscovery(targets.Interface, enumerate.WithCapture(pcap.New()))
	sweeper.SetNameResolution(false)
	problems.SetConflictSource(sweeper.IPConflicts)
	leg := &duplicateLeg{t: t, db: db, targets: targets, sweeper: sweeper, problems: problems}
	duplicate := expectedCondition{Rule: alerts.RuleIPDuplicate, Source: targets.Address}
	cleared := duplicate
	cleared.Resolved = true

	leg.sweep("baseline")
	findings := conditionFindings("baseline", storedAlerts(t, db, "baseline"), nil)

	awaitPast(t, due[0], due[0].Add(faultGrace), "baseline")
	leg.sweep("duplicate")
	leg.sweep("duplicate again")
	stored := storedAlerts(t, db, "duplicate")
	findings = append(findings, conditionFindings("duplicate", stored, []expectedCondition{duplicate})...)
	findings = append(findings, duplicateEvidenceFindings("duplicate", stored, targets)...)

	awaitPast(t, due[1], due[1].Add(faultGrace), "duplicate again")
	leg.sweep("duplicate cleared")
	findings = append(findings, conditionFindings("duplicate cleared", storedAlerts(t, db, "duplicate cleared"),
		[]expectedCondition{cleared})...)

	for _, finding := range findings {
		t.Errorf("duplicate IP: %s", finding)
	}
	t.Logf("duplicate IP: %s claimed by %s and %s: %d findings",
		targets.Address, targets.OwnerMAC, targets.ClaimerMAC, len(findings))
}

// TestNIACRogueDHCP is seed's consumer check for a rogue DHCP server: a
// server missing from seed's known list starts offering, then stops. It
// drives seed's rogue DHCP detector on the offers to a DHCP client the leg
// runs: one dhcp.rogue_server alert while the rogue offers, resolved once it
// has been quiet for the detector's window, nothing for the authorized
// server, and nothing else. scripts/snmp-acceptance-niac.sh starts the
// scenario and runs this as root with SEED_NIAC_ROGUE_TARGETS,
// SEED_NIAC_POLLER_MAC, SEED_NIAC_ROGUE_AT and SEED_NIAC_ROGUE_CLEAR_AT set.
func TestNIACRogueDHCP(t *testing.T) {
	requireRoot(t)
	var targets rogueTargets
	readTargets(t, "SEED_NIAC_ROGUE_TARGETS", &targets)
	if targets.Interface == "" || targets.Authorized == "" || targets.Rogue == "" || targets.QuietSeconds <= 0 {
		t.Fatal("the harness names no authorized and rogue server or quiet window; the check would assert nothing")
	}
	poller, err := net.ParseMAC(os.Getenv("SEED_NIAC_POLLER_MAC"))
	if err != nil {
		t.Fatal("SEED_NIAC_POLLER_MAC is unset; run scripts/snmp-acceptance-niac.sh")
	}
	due := unixTimes(t, "SEED_NIAC_ROGUE_AT", "SEED_NIAC_ROGUE_CLEAR_AT")
	db := dbtest.Open(t)
	store := db.Alerts()
	opener := pcap.New()
	quiet := time.Duration(targets.QuietSeconds) * time.Second
	rogue := dhcp.NewRogueDetector(&dhcp.RogueDetectorConfig{
		Interface: targets.Interface, KnownServers: []string{targets.Authorized}, AlertOnDetection: true,
	}, dhcp.WithCapture(opener), dhcp.WithQuietWindow(quiet))
	rogue.SetListener(condition.NewRogueDHCPAlerts(condition.NewTracker(alerts.RuleDHCPRogueServer, store, store),
		func() string { return targets.Interface }))
	if err = rogue.Start(); err != nil {
		t.Fatalf("start the rogue DHCP detector: %v", err)
	}
	t.Cleanup(func() { _ = rogue.Stop() })
	clientCtx, stopClient := context.WithCancel(t.Context())
	t.Cleanup(stopClient)
	go askForAddresses(clientCtx, t, opener, targets.Interface, poller)
	offering := expectedCondition{Rule: alerts.RuleDHCPRogueServer, Source: targets.Interface}
	stopped := offering
	stopped.Resolved = true

	time.Sleep(2 * discoverEvery)
	requireOffer(t, rogue, targets.Authorized, "baseline")
	findings := conditionFindings("baseline", storedAlerts(t, db, "baseline"), nil)

	awaitPast(t, due[0], due[0].Add(2*discoverEvery+faultGrace), "baseline")
	stored := storedAlerts(t, db, "rogue offering")
	findings = append(findings, conditionFindings("rogue offering", stored, []expectedCondition{offering})...)
	findings = append(findings, rogueEvidenceFindings("rogue offering", stored, targets.Interface,
		[]string{targets.Rogue})...)
	time.Sleep(2 * discoverEvery)
	findings = append(findings, conditionFindings("rogue offering again",
		storedAlerts(t, db, "rogue offering again"), []expectedCondition{offering})...)

	// The quiet window runs from the rogue's last offer, and the detector
	// checks it twice a window.
	awaitPast(t, due[1], due[1].Add(quiet+quiet/2+faultGrace), "rogue offering again")
	requireOffer(t, rogue, targets.Authorized, "rogue stopped")
	findings = append(findings, conditionFindings("rogue stopped", storedAlerts(t, db, "rogue stopped"),
		[]expectedCondition{stopped})...)

	for _, finding := range findings {
		t.Errorf("rogue DHCP: %s", finding)
	}
	t.Logf("rogue DHCP: %s beside authorized %s: %d findings", targets.Rogue, targets.Authorized, len(findings))
}

func requireRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Fatal("ARP and DHCP capture need root in the poller's namespace; run scripts/snmp-acceptance-niac.sh")
	}
}

// readTargets reads the targets file the environment variable name points at.
func readTargets(t *testing.T, name string, into any) {
	t.Helper()
	if err := readJSON(os.Getenv(name), into); err != nil {
		t.Fatalf("read %s: %v; run scripts/snmp-acceptance-niac.sh", name, err)
	}
}

// unixTimes reads the phase times the harness hands over, in order.
func unixTimes(t *testing.T, names ...string) []time.Time {
	t.Helper()
	times := make([]time.Time, 0, len(names))
	for _, name := range names {
		unix, err := strconv.ParseInt(os.Getenv(name), 10, 64)
		if err != nil {
			t.Fatalf("%s is unset; run scripts/snmp-acceptance-niac.sh", name)
		}
		times = append(times, time.Unix(unix, 0))
	}
	return times
}

// duplicateLeg sweeps the duplicate-IP scenario's network.
type duplicateLeg struct {
	t        *testing.T
	db       *database.DB
	targets  duplicateTargets
	sweeper  *enumerate.DeviceDiscovery
	problems *discovery.ProblemDetector
}

// sweep runs one discovery sweep, ARP conflict probe included, and the
// problem detector over what it found. A probe that could not run, or that
// heard no answer for the owner's address, would leave every duplicate check
// asserting nothing, so it stops the leg.
func (l *duplicateLeg) sweep(phase string) {
	t := l.t
	t.Helper()
	started := time.Now()
	if err := l.sweeper.Scan(t.Context()); err != nil {
		t.Fatalf("%s sweep: %v", phase, err)
	}
	probe := l.sweeper.LastConflictProbe()
	if probe.Unavailable != "" {
		t.Fatalf("%s: the ARP conflict probe could not run (%s); the duplicate checks would assert nothing",
			phase, probe.Unavailable)
	}
	if !slices.Contains(probe.Answered, l.targets.Address) {
		t.Fatalf("%s: the ARP conflict probe asked %d neighbours and heard nothing from %s (answered %v); "+
			"the duplicate checks would assert nothing", phase, probe.Asked, l.targets.Address, probe.Answered)
	}
	result, err := l.problems.Scan(t.Context(), l.sweeper.GetDevices())
	if err != nil {
		t.Fatalf("%s problem scan: %v", phase, err)
	}
	t.Logf("%s: swept %d devices in %s; probe asked %d, %d answered; %d duplicate addresses", phase,
		l.sweeper.Count(), time.Since(started).Round(time.Millisecond), probe.Asked, len(probe.Answered),
		len(result.IPConflicts))
	for _, conflict := range result.IPConflicts {
		t.Logf("%s: %s is answered by %v", phase, conflict.IPAddress, conflict.MACs)
	}
}

// requireOffer stops the leg when server has not offered in the last few
// asks: without its offers the rogue checks would assert nothing.
func requireOffer(t *testing.T, rogue *dhcp.RogueDetector, server, phase string) {
	t.Helper()
	for _, s := range rogue.GetDetectedServers() {
		if s.IP == server && time.Since(s.LastSeen) < 3*discoverEvery {
			t.Logf("%s: %s offered %d times, last %s ago", phase, server, s.OfferCount,
				time.Since(s.LastSeen).Round(time.Second))
			return
		}
	}
	t.Fatalf("%s: %s made no offer in the last %s; the rogue checks would assert nothing",
		phase, server, 3*discoverEvery)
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

// awaitPast checks the step just taken ended before the next phase is due,
// then sleeps until.
func awaitPast(t *testing.T, next, until time.Time, phase string) {
	t.Helper()
	if !time.Now().Before(next) {
		t.Fatalf("the %s step ended %s after the next phase was due; space the phases further apart",
			phase, time.Since(next).Round(time.Second))
	}
	t.Logf("%s done %s before the next phase was due", phase, time.Until(next).Round(time.Second))
	time.Sleep(time.Until(until))
}

// askForAddresses broadcasts a DHCPDISCOVER from poller every discoverEvery
// until ctx ends, as a client on the segment would.
func askForAddresses(ctx context.Context, t *testing.T, opener capture.Opener, iface string, poller net.HardwareAddr) {
	handle, err := opener.OpenLive(iface, 128, false, 100*time.Millisecond)
	if err != nil {
		t.Errorf("open %s for the DHCP client: %v", iface, err)
		return
	}
	defer handle.Close()
	tick := time.NewTicker(discoverEvery)
	defer tick.Stop()
	for {
		frame, frameErr := discoverFrame(poller, rand.Uint32())
		if frameErr == nil {
			frameErr = handle.WritePacketData(frame)
		}
		if frameErr != nil {
			t.Errorf("send DHCPDISCOVER: %v", frameErr)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// discoverFrame is a broadcast DHCPDISCOVER from mac asking for a broadcast
// reply, so every server's offer reaches the capture.
func discoverFrame(mac net.HardwareAddr, xid uint32) ([]byte, error) {
	eth := &layers.Ethernet{SrcMAC: mac, DstMAC: layers.EthernetBroadcast, EthernetType: layers.EthernetTypeIPv4}
	ip := &layers.IPv4{
		Version: 4, TTL: 64, Protocol: layers.IPProtocolUDP,
		SrcIP: net.IPv4zero.To4(), DstIP: net.IPv4bcast.To4(),
	}
	udp := &layers.UDP{SrcPort: 68, DstPort: 67}
	if err := udp.SetNetworkLayerForChecksum(ip); err != nil {
		return nil, err
	}
	request := &layers.DHCPv4{
		Operation: layers.DHCPOpRequest, HardwareType: layers.LinkTypeEthernet, HardwareLen: 6,
		Xid: xid, Flags: 0x8000, ClientHWAddr: mac,
		Options: layers.DHCPOptions{
			layers.NewDHCPOption(layers.DHCPOptMessageType, []byte{byte(layers.DHCPMsgTypeDiscover)}),
			layers.NewDHCPOption(layers.DHCPOptEnd, nil),
		},
	}
	buf := gopacket.NewSerializeBuffer()
	opts := gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true}
	if err := gopacket.SerializeLayers(buf, opts, eth, ip, udp, request); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
