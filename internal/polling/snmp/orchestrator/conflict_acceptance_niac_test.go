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
	"strings"
	"testing"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/capture"
	"github.com/MustardSeedNetworks/seed/internal/capture/pcap"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/dhcp"
	dhcpanomaly "github.com/MustardSeedNetworks/seed/internal/dhcp/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	discoveryanomaly "github.com/MustardSeedNetworks/seed/internal/discovery/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/discovery/enumerate"
	"github.com/MustardSeedNetworks/seed/internal/protocols/snmp"
	"github.com/MustardSeedNetworks/seed/internal/testutil"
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
// problem detector as seed runs them after every sweep: one duplicate-IP
// anomaly while the fault is active, and one alert for it through the anomaly
// alert bridge naming the owner and the claimer, both resolved once it
// clears, and nothing else. It then classes the two hosts and expects the
// unauthorized-device and flagged-device anomalies the same way. scripts/snmp-acceptance-niac.sh starts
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
	coord := anomalyPlatform(t, db, discoveryanomaly.Defs())
	duplicates, err := discoveryanomaly.New(coord, nil)
	if err != nil {
		t.Fatal(err)
	}
	problems := discovery.NewProblemDetector()
	problems.AddListener(duplicates)
	sweeper := enumerate.NewDeviceDiscovery(targets.Interface, enumerate.WithCapture(pcap.New()))
	sweeper.SetNameResolution(false)
	problems.SetConflictSource(sweeper.IPConflicts)
	leg := &duplicateLeg{t: t, targets: targets, sweeper: sweeper, problems: problems}
	duplicate := expectedCondition{Rule: discoveryanomaly.DefDuplicateIP, Source: targets.Address}
	cleared := duplicate
	cleared.Resolved = true
	open := expectedAnomaly{
		DefKey:  discoveryanomaly.DefDuplicateIP,
		Subject: anomaly.SubjectRef{Kind: anomaly.SubjectAddress, ID: targets.Address},
	}

	leg.sweep("baseline")
	findings := checkConflicts(t, db, "baseline", nil, nil)

	awaitPast(t, due[0], due[0].Add(faultGrace), "baseline")
	leg.sweep("duplicate")
	leg.sweep("duplicate again")
	findings = append(findings, checkConflicts(t, db, "duplicate",
		[]expectedAnomaly{open}, []expectedCondition{duplicate})...)
	findings = append(findings, duplicateEvidenceFindings("duplicate", storedAlerts(t, db, "duplicate"), targets)...)

	awaitPast(t, due[1], due[1].Add(faultGrace), "duplicate again")
	leg.sweep("duplicate cleared")
	findings = append(findings, checkConflicts(t, db, "duplicate cleared", nil, []expectedCondition{cleared})...)
	findings = append(findings, leg.authorizationFindings(db, coord, cleared)...)

	for _, finding := range findings {
		t.Errorf("duplicate IP: %s", finding)
	}
	t.Logf("duplicate IP: %s claimed by %s and %s: %d findings",
		targets.Address, targets.OwnerMAC, targets.ClaimerMAC, len(findings))
}

// TestNIACBadMask is seed's consumer check for NIAC's bad_mask fault. It
// drives seed's discovery sweep, discovery's SNMP collector with the
// profiler's MIB selection over every device the sweep found, and the problem
// detector over the result: one bad-mask anomaly for the widened address
// while the fault is active, and one alert for it through the anomaly alert
// bridge carrying both prefix lengths, both resolved once the mask is
// restored, and nothing for the healthy servers. The poller has no default
// route, so no gateway speaks for the network. scripts/snmp-acceptance-niac.sh
// starts the scenario and runs this as root with SEED_NIAC_MASK_TARGETS,
// SEED_NIAC_MASK_AT and SEED_NIAC_MASK_CLEAR_AT set.
func TestNIACBadMask(t *testing.T) {
	requireRoot(t)
	var targets maskTargets
	readTargets(t, "SEED_NIAC_MASK_TARGETS", &targets)
	if targets.Interface == "" || targets.Address == "" || len(targets.Agents) < 3 ||
		targets.PrefixBits == targets.NetworkBits {
		t.Fatal("the harness names no faulted address with a changed prefix among three agents; " +
			"the check would assert nothing")
	}
	due := unixTimes(t, "SEED_NIAC_MASK_AT", "SEED_NIAC_MASK_CLEAR_AT")
	db := dbtest.Open(t)
	coord := anomalyPlatform(t, db, discoveryanomaly.Defs())
	wired, err := discoveryanomaly.New(coord, nil)
	if err != nil {
		t.Fatal(err)
	}
	problems := discovery.NewProblemDetector()
	problems.AddListener(wired)
	sweeper := enumerate.NewDeviceDiscovery(targets.Interface, enumerate.WithCapture(pcap.New()))
	sweeper.SetNameResolution(false)
	session := &snmp.Session{SNMPConfig: config.DefaultConfig().SNMP}
	for _, agent := range targets.Agents {
		community := snmp.Community{String: agent.Community}
		if !slices.Contains(session.Communities, community) {
			session.Communities = append(session.Communities, community)
		}
	}
	leg := &maskLeg{
		t: t, targets: targets, sweeper: sweeper, problems: problems,
		collector: discovery.NewSNMPCollector(testutil.StaticSNMPCredentials{Session: session},
			*discovery.DefaultProfilerConfig().SNMPMIBs),
	}
	masked := expectedCondition{Rule: discoveryanomaly.DefBadMask, Source: targets.Address}
	restored := masked
	restored.Resolved = true
	open := expectedAnomaly{
		DefKey:  discoveryanomaly.DefBadMask,
		Subject: anomaly.SubjectRef{Kind: anomaly.SubjectAddress, ID: targets.Address},
	}

	leg.sweep("baseline")
	findings := checkConflicts(t, db, "baseline", nil, nil)

	awaitPast(t, due[0], due[0].Add(faultGrace), "baseline")
	leg.sweep("bad mask")
	leg.sweep("bad mask again")
	findings = append(findings, checkConflicts(t, db, "bad mask",
		[]expectedAnomaly{open}, []expectedCondition{masked})...)
	findings = append(findings, maskEvidenceFindings("bad mask", storedAlerts(t, db, "bad mask"), targets)...)

	awaitPast(t, due[1], due[1].Add(faultGrace), "bad mask again")
	leg.sweep("mask restored")
	findings = append(findings, checkConflicts(t, db, "mask restored", nil, []expectedCondition{restored})...)

	for _, finding := range findings {
		t.Errorf("bad mask: %s", finding)
	}
	t.Logf("bad mask: %s on %s served as /%d on a /%d network: %d findings",
		targets.Address, targets.Device, targets.PrefixBits, targets.NetworkBits, len(findings))
}

// TestNIACRogueDHCP is seed's consumer check for a rogue DHCP server: a
// server missing from seed's known list starts offering, then stops. It
// drives seed's rogue DHCP detector on the offers to a DHCP client the leg
// runs: one rogue DHCP anomaly on the interface while the rogue offers, and
// one alert for it through the anomaly alert bridge, both resolved once it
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
	coord := anomalyPlatform(t, db, dhcpanomaly.Defs())
	rogues, err := dhcpanomaly.New(coord, func() string { return targets.Interface }, nil)
	if err != nil {
		t.Fatal(err)
	}
	opener := pcap.New()
	quiet := time.Duration(targets.QuietSeconds) * time.Second
	rogue := dhcp.NewRogueDetector(&dhcp.RogueDetectorConfig{
		Interface: targets.Interface, KnownServers: []dhcp.KnownServer{{Address: targets.Authorized}}, AlertOnDetection: true,
	}, dhcp.WithCapture(opener), dhcp.WithQuietWindow(quiet))
	rogue.SetListener(rogues)
	if err = rogue.Start(); err != nil {
		t.Fatalf("start the rogue DHCP detector: %v", err)
	}
	t.Cleanup(func() { _ = rogue.Stop() })
	clientCtx, stopClient := context.WithCancel(t.Context())
	t.Cleanup(stopClient)
	go askForAddresses(clientCtx, t, opener, targets.Interface, poller)
	offering := expectedCondition{Rule: dhcpanomaly.DefRogueServer, Source: targets.Interface}
	stopped := offering
	stopped.Resolved = true
	open := expectedAnomaly{
		DefKey:  dhcpanomaly.DefRogueServer,
		Subject: anomaly.SubjectRef{Kind: anomaly.SubjectInterface, ID: targets.Interface},
	}

	time.Sleep(2 * discoverEvery)
	requireOffer(t, rogue, targets.Authorized, "baseline")
	findings := checkConflicts(t, db, "baseline", nil, nil)

	awaitPast(t, due[0], due[0].Add(2*discoverEvery+faultGrace), "baseline")
	findings = append(findings, checkConflicts(t, db, "rogue offering",
		[]expectedAnomaly{open}, []expectedCondition{offering})...)
	findings = append(findings, rogueEvidenceFindings("rogue offering", storedAlerts(t, db, "rogue offering"),
		targets.Interface, []string{targets.Rogue})...)
	time.Sleep(2 * discoverEvery)
	findings = append(findings, checkConflicts(t, db, "rogue offering again",
		[]expectedAnomaly{open}, []expectedCondition{offering})...)

	// The quiet window runs from the rogue's last offer, and the detector
	// checks it twice a window.
	awaitPast(t, due[1], due[1].Add(quiet+quiet/2+faultGrace), "rogue offering again")
	requireOffer(t, rogue, targets.Authorized, "rogue stopped")
	findings = append(findings, checkConflicts(t, db, "rogue stopped", nil, []expectedCondition{stopped})...)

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

// authorizationFindings classes two devices the sweep found, the owner
// unauthorized and the claimer flagged, and expects one anomaly and one alert
// for each after the next sweep. Classing both authorized must resolve them.
// earlier is the alert the duplicate address left behind.
func (l *duplicateLeg) authorizationFindings(
	db *database.DB, coord *anomaly.Coordinator, earlier expectedCondition,
) []string {
	t := l.t
	t.Helper()
	auths, err := discoveryanomaly.NewAuthorizations(coord, db.DeviceAuthorizations(), l.sweeper.GetDevice, nil)
	if err != nil {
		t.Fatal(err)
	}
	owner, claimer := strings.ToUpper(l.targets.OwnerMAC), strings.ToUpper(l.targets.ClaimerMAC)
	class := func(mac string, class discovery.AuthorizationClass) {
		t.Helper()
		if _, _, setErr := auths.Set(t.Context(), mac, class, "harness", time.Now()); setErr != nil {
			t.Fatalf("class %s %s: %v", mac, class, setErr)
		}
	}
	class(owner, discovery.AuthorizationUnauthorized)
	class(claimer, discovery.AuthorizationFlagged)
	l.sweep("classed devices")
	if err = auths.Sweep(t.Context(), l.sweeper.GetDevices(), time.Now()); err != nil {
		t.Fatal(err)
	}
	conditions := []expectedCondition{
		{Rule: discoveryanomaly.DefUnauthorizedDevice, Source: owner},
		{Rule: discoveryanomaly.DefFlaggedDevice, Source: claimer},
	}
	var open []expectedAnomaly
	for _, c := range conditions {
		open = append(open, expectedAnomaly{
			DefKey: c.Rule, Subject: anomaly.SubjectRef{Kind: anomaly.SubjectDevice, ID: c.Source},
		})
	}
	findings := checkConflicts(t, db, "classed devices", open, append(conditions, earlier))

	class(owner, discovery.AuthorizationAuthorized)
	class(claimer, discovery.AuthorizationAuthorized)
	for i := range conditions {
		conditions[i].Resolved = true
	}
	return append(findings, checkConflicts(t, db, "authorized devices", nil, append(conditions, earlier))...)
}

// maskLeg sweeps the bad-mask scenario's network.
type maskLeg struct {
	t         *testing.T
	targets   maskTargets
	sweeper   *enumerate.DeviceDiscovery
	collector *discovery.SNMPCollector
	problems  *discovery.ProblemDetector
}

// sweep runs one discovery sweep, reads every device it found over SNMP, and
// runs the problem detector over the result. An agent the sweep did not find,
// or whose IP-MIB served no address, would leave the mask checks asserting
// nothing, so it stops the leg.
func (l *maskLeg) sweep(phase string) {
	t := l.t
	t.Helper()
	started := time.Now()
	if err := l.sweeper.Scan(t.Context()); err != nil {
		t.Fatalf("%s sweep: %v", phase, err)
	}
	devices := l.sweeper.GetDevices()
	for _, dev := range devices {
		data, err := l.collector.Collect(t.Context(), dev.IP)
		if err != nil {
			t.Fatalf("%s: read %s over SNMP: %v", phase, dev.IP, err)
		}
		dev.SNMPData = data
	}
	for _, agent := range l.targets.Agents {
		i := slices.IndexFunc(devices, func(d *discovery.DiscoveredDevice) bool { return d.IP == agent.Address })
		if i < 0 {
			t.Fatalf("%s: the sweep did not find %s at %s; the mask checks would assert nothing",
				phase, agent.Name, agent.Address)
		}
		data := devices[i].SNMPData
		if data.System == nil || len(data.IPAddresses) == 0 {
			t.Fatalf("%s: %s served no IP-MIB address (errors %v); the mask checks would assert nothing",
				phase, agent.Name, data.Errors)
		}
		for _, a := range data.IPAddresses {
			t.Logf("%s: %s reads %s/%d on ifIndex %d, beside %d routes", phase, agent.Name, a.Address, a.Prefix,
				a.IfIndex, len(data.Routing))
		}
	}
	result, err := l.problems.Scan(t.Context(), devices)
	if err != nil {
		t.Fatalf("%s problem scan: %v", phase, err)
	}
	t.Logf("%s: swept and read %d devices in %s", phase, len(devices), time.Since(started).Round(time.Millisecond))
	for _, problem := range result.Problems {
		if problem.Type == discovery.ProblemTypeBadMask {
			t.Logf("%s: bad mask: %s", phase, problem.Description)
		}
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
