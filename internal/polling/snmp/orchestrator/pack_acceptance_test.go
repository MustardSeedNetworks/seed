package orchestrator_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	snmpanomaly "github.com/MustardSeedNetworks/seed/internal/polling/snmp/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/arp"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/bgp4"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/cdp"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/fdb"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/hostresources"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/iftable"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/ipsla"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/lldp"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/poe"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/routing"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/stp"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/sysinfo"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/orchestrator"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/ifrate"
)

// The NIAC pack acceptance (seed plan S4-2, niac plan P3-2) runs every
// collector against every SNMP agent of a NIAC scenario pack and compares what
// they found with the pack's manifest, then what seed's topology drew from it
// with the pack's links, then what seed's alert pipeline raised once NIAC took
// one interface down. Its device-fault leg (niac plan P2-4) runs NIAC's
// resource-pressure scenario and compares what seed raised, and what it read
// once the faults cleared, with the faults NIAC injected. The live halves need
// a running simulation and live in pack_acceptance_niac_test.go and
// resource_acceptance_niac_test.go; this file holds the parts that decide the
// verdict, so they are tested without one.

// packObservation is one collector's entry in NIAC's expectedObservations.
type packObservation struct {
	Devices int `json:"devices"`
	Rows    int `json:"rows,omitempty"`
}

// rowRecorder is the Publisher for one device. Collect publishes
// synchronously, so the recorder holds the row count of whichever collector
// ran last; the caller reads it after each Collect. Every observation is then
// handed on to next, the sink the topology consumers read from.
type rowRecorder struct {
	rows int
	// poller is the polling host's own MAC, in the collector's canonical
	// form. NIAC places the poller on a spare port of its attachment pool, so
	// the pool switch learns it on a port the manifest does not describe.
	poller string
	next   orchestrator.Publisher
}

func (r *rowRecorder) PublishSysInfo(ctx context.Context, obs sysinfo.Observation) error {
	r.rows = 1
	return r.next.PublishSysInfo(ctx, obs)
}

func (r *rowRecorder) PublishIfTable(ctx context.Context, obs iftable.Observation) error {
	r.rows = len(obs.Rows)
	return r.next.PublishIfTable(ctx, obs)
}

func (r *rowRecorder) PublishLLDP(ctx context.Context, obs lldp.Observation) error {
	r.rows = len(obs.Neighbors)
	return r.next.PublishLLDP(ctx, obs)
}

func (r *rowRecorder) PublishCDP(ctx context.Context, obs cdp.Observation) error {
	r.rows = len(obs.Neighbors)
	return r.next.PublishCDP(ctx, obs)
}

func (r *rowRecorder) PublishARP(ctx context.Context, obs arp.Observation) error {
	r.rows = len(obs.Entries)
	return r.next.PublishARP(ctx, obs)
}

// PublishFDB counts bridge ports, not MAC entries: NIAC's manifest counts the
// switch ports an endpoint is learned on, and one port can carry many MACs.
// The poller's own entry is left out; it belongs to the test, not the pack.
func (r *rowRecorder) PublishFDB(ctx context.Context, obs fdb.Observation) error {
	ports := make(map[uint32]struct{}, len(obs.Entries))
	for _, entry := range obs.Entries {
		if entry.MACAddress == r.poller {
			continue
		}
		ports[entry.BridgePort] = struct{}{}
	}
	r.rows = len(ports)
	return r.next.PublishFDB(ctx, obs)
}

func (r *rowRecorder) PublishRouting(ctx context.Context, obs routing.Observation) error {
	r.rows = len(obs.Routes)
	return r.next.PublishRouting(ctx, obs)
}

func (r *rowRecorder) PublishHostResources(ctx context.Context, obs hostresources.Observation) error {
	r.rows = len(obs.Storage) + len(obs.Processors)
	return r.next.PublishHostResources(ctx, obs)
}

func (r *rowRecorder) PublishBGP4(ctx context.Context, obs bgp4.Observation) error {
	r.rows = len(obs.Peers)
	return r.next.PublishBGP4(ctx, obs)
}

func (r *rowRecorder) PublishSTP(ctx context.Context, obs stp.Observation) error {
	r.rows = len(obs.Ports)
	return r.next.PublishSTP(ctx, obs)
}

func (r *rowRecorder) PublishIPSLA(ctx context.Context, obs ipsla.Observation) error {
	r.rows = len(obs.Operations)
	return r.next.PublishIPSLA(ctx, obs)
}

func (r *rowRecorder) PublishPoE(ctx context.Context, obs poe.Observation) error {
	r.rows = len(obs.Ports)
	return r.next.PublishPoE(ctx, obs)
}

// packResult is one collector's outcome on one agent.
type packResult struct {
	Collector string
	Agent     string
	Rows      int
	Err       error
}

// agentRows renders each agent's row count per collector on one line, agents
// and collectors in a stable order.
func agentRows(results []packResult) []string {
	byAgent := make(map[string][]packResult)
	for _, result := range results {
		byAgent[result.Agent] = append(byAgent[result.Agent], result)
	}
	lines := make([]string, 0, len(byAgent))
	for _, agent := range slices.Sorted(maps.Keys(byAgent)) {
		var line strings.Builder
		line.WriteString(agent + ":")
		for _, result := range byAgent[agent] {
			if result.Err != nil {
				fmt.Fprintf(&line, " %s=error", result.Collector)
				continue
			}
			fmt.Fprintf(&line, " %s=%d", result.Collector, result.Rows)
		}
		lines = append(lines, line.String())
	}
	return lines
}

// packTally is what one collector found across a pack.
type packTally struct {
	Devices int
	Rows    int
	Errors  []string
}

// tallyResults sums per-agent results by collector. An agent counts toward a
// collector when that collector found at least one row there, which is how
// NIAC counts the devices that author something the collector reads.
func tallyResults(results []packResult) map[string]packTally {
	tallies := make(map[string]packTally)
	for _, result := range results {
		tally := tallies[result.Collector]
		switch {
		case result.Err != nil:
			tally.Errors = append(tally.Errors, fmt.Sprintf("%s: %v", result.Agent, result.Err))
		case result.Rows > 0:
			tally.Devices++
			tally.Rows += result.Rows
		}
		tallies[result.Collector] = tally
	}
	return tallies
}

// packFindings compares the tallies with the manifest. A collector that
// errors on an agent is a finding whether or not the pack promises anything
// for it: an agent that serves no table should answer with an empty one.
// Rows are compared only where the manifest counts them.
func packFindings(expected map[string]packObservation, tallies map[string]packTally) []string {
	var findings []string
	for _, collector := range slices.Sorted(maps.Keys(tallies)) {
		for _, failure := range tallies[collector].Errors {
			findings = append(findings, fmt.Sprintf("%s: collect failed on %s", collector, failure))
		}
	}
	for _, collector := range slices.Sorted(maps.Keys(expected)) {
		want, got := expected[collector], tallies[collector]
		if got.Devices != want.Devices {
			findings = append(findings, fmt.Sprintf(
				"%s: found rows on %d devices, the manifest promises %d", collector, got.Devices, want.Devices))
		}
		if want.Rows > 0 && got.Rows != want.Rows {
			findings = append(findings, fmt.Sprintf(
				"%s: found %d rows, the manifest promises %d", collector, got.Rows, want.Rows))
		}
	}
	return findings
}

// packLink is one pair of the pack's SNMP agents that the pack cables
// together, or whose forwarding database places one behind the other's port.
// Seed draws one link per pair of nodes whatever the number of cables, so the
// pair, ordered by name, is the unit both sides are compared in.
type packLink [2]string

func newPackLink(a, b string) packLink {
	if b < a {
		a, b = b, a
	}
	return packLink{a, b}
}

func (l packLink) String() string { return l[0] + " -- " + l[1] }

// topologyFindings compares the links seed's topology reconcilers drew with
// the pack's authored ones. Both directions are findings: a missing link is a
// cable the topology map leaves out, an extra one is a cable it invents.
func topologyFindings(authored, drawn []packLink) []string {
	want := make(map[packLink]bool, len(authored))
	for _, link := range authored {
		want[newPackLink(link[0], link[1])] = true
	}
	got := make(map[packLink]bool, len(drawn))
	for _, link := range drawn {
		got[newPackLink(link[0], link[1])] = true
	}
	var findings []string
	for _, link := range slices.SortedFunc(maps.Keys(want), comparePackLinks) {
		if !got[link] {
			findings = append(findings, "topology: no link drawn for authored "+link.String())
		}
	}
	for _, link := range slices.SortedFunc(maps.Keys(got), comparePackLinks) {
		if !want[link] {
			findings = append(findings, "topology: link drawn for "+link.String()+", which the pack does not author")
		}
	}
	return findings
}

func comparePackLinks(a, b packLink) int {
	return strings.Compare(a.String(), b.String())
}

// packFault is the interface the harness has NIAC take down once the baseline
// poll is over: a link_down fault in a behaviour timeline of the pack.
// Far is the port at the other end of its cable, which loses its link with it;
// empty when seed does not poll that device.
type packFault struct {
	packPort

	Far packPort `json:"far"`
}

// packPort is one interface of a device in the pack.
type packPort struct {
	Device    string `json:"device"`
	Interface string `json:"interface"`
}

// packSTPChange is the switch the harness has NIAC signal a spanning-tree
// topology change on, in the same phase as the packFault.
type packSTPChange struct {
	Device string `json:"device"`
}

// linkDownDetections is what the faults' links going down must raise: the
// SNMP anomaly snmp-interface-down at both ends of the cut cable, which the
// baseline poll read up, and on the PSE port whose power NIAC cut, since
// poe_loss takes the carrier with it, as a real powered device does.
func linkDownDetections(fault packFault, loss packPoELoss) []expectedDetection {
	want := []expectedDetection{{
		Def: snmpanomaly.DefInterfaceDown, Subject: fault.Device + "/" + fault.Interface, Fault: "took down",
	}}
	if fault.Far.Device != "" {
		want = append(want, expectedDetection{
			Def: snmpanomaly.DefInterfaceDown, Subject: fault.Far.Device + "/" + fault.Far.Interface,
			Fault: "took down from its far end",
		})
	}
	if loss.Device != "" {
		want = append(want, expectedDetection{
			Def: snmpanomaly.DefInterfaceDown, Subject: loss.Device + "/" + loss.Interface, Fault: "cut the power on",
		})
	}
	return want
}

// countFinding reports a rule raised other than once for one injected fault.
func countFinding(count int, rule, subject, verb string) []string {
	switch {
	case count == 0:
		return []string{fmt.Sprintf("alerts: no %s for %s, which NIAC %s", rule, subject, verb)}
	case count > 1:
		return []string{fmt.Sprintf("alerts: %d %s alerts for %s, want one", count, rule, subject)}
	}
	return nil
}

// packAgent is one SNMP agent of a simulation, at its first address.
type packAgent struct {
	Name      string `json:"name"`
	Address   string `json:"address"`
	Community string `json:"community"`
}

// resourceTargets is what scripts/snmp-acceptance-niac.sh reads out of NIAC's
// resource-pressure scenario: every SNMP agent, the one it faults, that
// agent's RAM and fixed-disk hrStorage rows, and the connected route its
// bad_mask fault replaces. The faults are memory_percent, disk_percent,
// cpu_percent and bad_mask in one phase, cleared together when it ends.
type resourceTargets struct {
	Scenario    string      `json:"scenario"`
	Agents      []packAgent `json:"agents"`
	Device      string      `json:"device"`
	Interface   string      `json:"interface"`
	MemoryIndex uint32      `json:"memoryIndex"`
	DiskIndex   uint32      `json:"diskIndex"`
	Prefix      string      `json:"prefix"`
}

// phaseDetections are the anomalies the leg's fault phase must raise on the
// faulted server: memory_percent and disk_percent on its RAM and disk rows,
// cpu_percent on the device, and fcs_errors and high_utilization on its
// interface. Here bad_mask is checked by the route.withdrawn alert; its
// anomaly, wired-bad-mask, comes from discovery's problem detector, which
// TestNIACBadMask drives.
func (t resourceTargets) phaseDetections() []expectedDetection {
	storage := func(index uint32) string { return fmt.Sprintf("%s/storage/%d", t.Device, index) }
	port := t.Device + "/" + t.Interface
	return []expectedDetection{
		{snmpanomaly.DefHighMemory, storage(t.MemoryIndex), "faulted with memory_percent"},
		{snmpanomaly.DefHighDisk, storage(t.DiskIndex), "faulted with disk_percent"},
		{snmpanomaly.DefHighCPU, t.Device, "faulted with cpu_percent"},
		{snmpanomaly.DefFCSErrors, port, "faulted with fcs_errors"},
		{snmpanomaly.DefHighUtilization, port, "faulted with high_utilization"},
	}
}

// rebootDetections is the anomaly the leg's reboot phase must raise.
func (t resourceTargets) rebootDetections() []expectedDetection {
	return []expectedDetection{{snmpanomaly.DefDeviceRebooted, t.Device, "rebooted"}}
}

// unexplainedAlerts reports every alert in a poll no fault was active for.
func unexplainedAlerts(raised []*alerts.Alert) []string {
	findings := make([]string, 0, len(raised))
	for _, alert := range raised {
		findings = append(findings, fmt.Sprintf("alerts: %s on %s (%q), which no active fault explains",
			alert.Rule, alert.Source, alert.Title))
	}
	return findings
}

// resourceAlertFindings compares what seed's alert pipeline raised while the
// faults were active with the faults: bad_mask widens the interface's prefix,
// which withdraws its connected route. The memory, disk, CPU, FCS and
// utilization faults are SNMP anomalies, whose alerts the anomaly bridge
// raises (bridgedAlertFindings), so the pipeline must raise nothing for them;
// any alert the faults do not explain is a finding, the healthy control's
// included.
func resourceAlertFindings(targets resourceTargets, raised []*alerts.Alert) []string {
	var findings []string
	mask := 0
	for _, alert := range raised {
		if alert.Source == targets.Device && alert.Rule == alerts.RuleRouteWithdrawn &&
			withdraws(alert, targets.Prefix) {
			mask++
			continue
		}
		findings = append(findings, fmt.Sprintf("alerts: %s on %s (%q), which the faults do not explain",
			alert.Rule, alert.Source, alert.Title))
	}
	return append(findings, countFinding(mask, alerts.RuleRouteWithdrawn, targets.Device+" "+targets.Prefix,
		"faulted with bad_mask")...)
}

// withdraws reports whether a route.withdrawn alert lists prefix.
func withdraws(alert *alerts.Alert, prefix string) bool {
	var evidence alerts.RouteWithdrawnEvidence
	if json.Unmarshal([]byte(alert.Metadata), &evidence) != nil {
		return false
	}
	return slices.ContainsFunc(evidence.Routes, func(r alerts.RouteWithdrawal) bool { return r.Prefix == prefix })
}

// hostSnapshot is what seed's host_resources and routing collectors read
// from one agent: used bytes per hrStorage row, load per processor, and the
// prefixes in its routing table.
type hostSnapshot struct {
	Used     map[uint32]uint64
	Load     map[uint32]int
	Prefixes []string
}

func (s hostSnapshot) equal(o hostSnapshot) bool {
	return maps.Equal(s.Used, o.Used) && maps.Equal(s.Load, o.Load) && slices.Equal(s.Prefixes, o.Prefixes)
}

func (s hostSnapshot) String() string {
	return fmt.Sprintf("used %v, load %v, routes %v", s.Used, s.Load, s.Prefixes)
}

// clearFindings compares what seed read from every agent once the faults
// cleared with what it read before they began. NIAC restores the exact
// baseline, so any difference is a fault seed still sees, or one it never saw
// go.
func clearFindings(baseline, cleared map[string]hostSnapshot) []string {
	var findings []string
	for _, agent := range slices.Sorted(maps.Keys(baseline)) {
		after, read := cleared[agent]
		switch {
		case !read:
			findings = append(findings, "clear: no host_resources or routing read from "+agent)
		case !after.equal(baseline[agent]):
			findings = append(findings, fmt.Sprintf("clear: %s reads %s once the faults cleared, baseline %s",
				agent, after, baseline[agent]))
		}
	}
	return findings
}

// hostRecorder is the Publisher for the device-fault leg: it keeps each
// agent's latest host_resources and routing readings as a hostSnapshot and hands every
// observation on to the sink the alert pipeline reads.
type hostRecorder struct {
	orchestrator.Publisher

	mu    sync.Mutex
	hosts map[string]hostSnapshot
}

func newHostRecorder(next orchestrator.Publisher) *hostRecorder {
	return &hostRecorder{Publisher: next, hosts: make(map[string]hostSnapshot)}
}

func (r *hostRecorder) PublishHostResources(ctx context.Context, obs hostresources.Observation) error {
	used := make(map[uint32]uint64, len(obs.Storage))
	for _, row := range obs.Storage {
		used[row.Index] = row.UsedBytes
	}
	load := make(map[uint32]int, len(obs.Processors))
	for _, row := range obs.Processors {
		load[row.Index] = row.LoadPct
	}
	r.mu.Lock()
	snapshot := r.hosts[obs.TargetID]
	snapshot.Used, snapshot.Load = used, load
	r.hosts[obs.TargetID] = snapshot
	r.mu.Unlock()
	return r.Publisher.PublishHostResources(ctx, obs)
}

func (r *hostRecorder) PublishRouting(ctx context.Context, obs routing.Observation) error {
	prefixes := make([]string, 0, len(obs.Routes))
	for _, route := range obs.Routes {
		prefixes = append(prefixes, routeCIDR(route.Destination, route.Mask))
	}
	slices.Sort(prefixes)
	r.mu.Lock()
	snapshot := r.hosts[obs.TargetID]
	snapshot.Prefixes = slices.Compact(prefixes)
	r.hosts[obs.TargetID] = snapshot
	r.mu.Unlock()
	return r.Publisher.PublishRouting(ctx, obs)
}

// routeCIDR renders a route the way seed's route alerts name it: CIDR, or
// dest/mask when the mask is not contiguous.
func routeCIDR(dest, mask string) string {
	if m := net.ParseIP(mask).To4(); m != nil {
		if ones, bits := net.IPMask(m).Size(); bits != 0 {
			return fmt.Sprintf("%s/%d", dest, ones)
		}
	}
	return dest + "/" + mask
}

// take returns every agent's snapshot since the last take and starts afresh,
// so a poll that reaches an agent no longer is not read as an unchanged one.
func (r *hostRecorder) take() map[string]hostSnapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	hosts := r.hosts
	r.hosts = make(map[string]hostSnapshot)
	return hosts
}

// detectingPublisher hands every observation on to next, then runs seed's
// SNMP anomaly rules over it the way the poller does (orchestrator
// ratingSink): interface counters are rated against the target's previous
// poll with the same [ifrate.Rater], and every detection is kept until take.
type detectingPublisher struct {
	orchestrator.Publisher

	detector *snmpanomaly.Detector
	rater    *ifrate.Rater

	mu  sync.Mutex
	got []anomaly.Detection
}

func newDetectingPublisher(next orchestrator.Publisher) *detectingPublisher {
	return &detectingPublisher{Publisher: next, detector: snmpanomaly.NewDetector(), rater: ifrate.NewRater()}
}

func (p *detectingPublisher) keep(detections []anomaly.Detection) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.got = append(p.got, detections...)
}

// take returns the detections since the last take and starts afresh.
func (p *detectingPublisher) take() []anomaly.Detection {
	p.mu.Lock()
	defer p.mu.Unlock()
	got := p.got
	p.got = nil
	return got
}

func (p *detectingPublisher) PublishSysInfo(ctx context.Context, obs sysinfo.Observation) error {
	if err := p.Publisher.PublishSysInfo(ctx, obs); err != nil {
		return err
	}
	p.keep(p.detector.SysInfo(obs))
	return nil
}

func (p *detectingPublisher) PublishIfTable(ctx context.Context, obs iftable.Observation) error {
	if err := p.Publisher.PublishIfTable(ctx, obs); err != nil {
		return err
	}
	p.keep(p.detector.IfTable(obs, p.rater.Observe(obs.RateSnapshot())))
	return nil
}

func (p *detectingPublisher) PublishHostResources(ctx context.Context, obs hostresources.Observation) error {
	if err := p.Publisher.PublishHostResources(ctx, obs); err != nil {
		return err
	}
	p.keep(p.detector.HostResources(obs))
	return nil
}

func (p *detectingPublisher) PublishSTP(ctx context.Context, obs stp.Observation) error {
	if err := p.Publisher.PublishSTP(ctx, obs); err != nil {
		return err
	}
	p.keep(p.detector.STP(obs))
	return nil
}

// expectedDetection is an anomaly a fault must raise: the catalog entry, the
// subject it is about, and the fault that explains it.
type expectedDetection struct {
	Def, Subject, Fault string
}

// detectionFindings compares detections with the faults that explain them.
// Every expected detection must appear at least once: a rate rule can see a
// fault on more than one poll. A detection no fault explains is a finding.
// With want empty it asserts that nothing was detected.
func detectionFindings(want []expectedDetection, got []anomaly.Detection) []string {
	findings := unexplainedDetections(want, got)
	for _, w := range want {
		if !slices.ContainsFunc(got, w.matches) {
			findings = append(findings, fmt.Sprintf("anomalies: no %s for %s, which NIAC %s",
				w.Def, w.Subject, w.Fault))
		}
	}
	return findings
}

// unexplainedDetections reports every detection none of want explains,
// without requiring any of want to appear.
func unexplainedDetections(want []expectedDetection, got []anomaly.Detection) []string {
	var findings []string
	for _, d := range got {
		if !slices.ContainsFunc(want, func(w expectedDetection) bool { return w.matches(d) }) {
			findings = append(findings, fmt.Sprintf("anomalies: %s on %s (%q), which the faults do not explain",
				d.DefKey, d.Subject.ID, d.Evidence[snmpanomaly.EvidenceFinding]))
		}
	}
	return findings
}

func (w expectedDetection) matches(d anomaly.Detection) bool {
	return w.Def == d.DefKey && w.Subject == d.Subject.ID
}

// packBaselineCondition is a reading the pack's manifest declares it serves
// from the first poll, with no fault injected: the recorded state of a
// walk-backed device, such as a VMware host's nearly full datastores. Rule is
// seed's anomaly rule ID (niac-go internal/scenario/baseline_conditions.go).
type packBaselineCondition struct {
	Rule         string `json:"rule"`
	Device       string `json:"device"`
	StorageIndex int    `json:"storageIndex"`
	StorageDescr string `json:"storageDescr"`
}

// baselineDetections is what the baseline poll must detect: each condition
// the manifest declares. A condition under a rule this suite cannot place on a
// subject is a finding, since skipping it would leave the declaration unchecked.
func baselineDetections(conditions []packBaselineCondition) ([]expectedDetection, []string) {
	var (
		want     []expectedDetection
		findings []string
	)
	for _, c := range conditions {
		if c.Rule != snmpanomaly.DefHighDisk {
			findings = append(findings, fmt.Sprintf("baseline: NIAC declares %s on %s storage %d (%s), "+
				"a rule this suite cannot check", c.Rule, c.Device, c.StorageIndex, c.StorageDescr))
			continue
		}
		want = append(want, expectedDetection{
			Def:     c.Rule,
			Subject: c.Device + "/storage/" + strconv.Itoa(c.StorageIndex),
			Fault:   "declares as its baseline (" + c.StorageDescr + ")",
		})
	}
	return want, findings
}

// packFinding is a fault the pack itself authors on a polled device's
// interface: the finding each pack ships so a cold-start demo has something to
// find (niac-go internal/scenario/pack_findings.go).
type packFinding struct {
	Device    string `json:"device"`
	Interface string `json:"interface"`
	Type      string `json:"type"`
	Value     int    `json:"value"`
}

// detection is the anomaly seed raises for the finding: for a counter fault
// once two polls rate the port's counters, for half_duplex from the port's
// dot3StatsDuplexStatus. False for a busy port under the utilization
// threshold, a fault the pack's polls cannot see (a service fault), or one that
// takes a link down, which the manifest's downInterfaces covers at both ends.
func (f packFinding) detection() (expectedDetection, bool) {
	var def string
	switch {
	case f.Type == "fcs_errors":
		def = snmpanomaly.DefFCSErrors
	case f.Type == "interface_errors":
		def = snmpanomaly.DefInterfaceErrors
	case f.Type == "packet_discards":
		def = snmpanomaly.DefPacketDiscards
	case f.Type == "half_duplex":
		def = snmpanomaly.DefHalfDuplex
	case f.Type == "high_utilization" && float64(f.Value) >= snmpanomaly.UtilizationPercent:
		def = snmpanomaly.DefHighUtilization
	default:
		return expectedDetection{}, false
	}
	return expectedDetection{Def: def, Subject: f.Device + "/" + f.Interface, Fault: "authors " + f.Type + " on"}, true
}

// downDetections is what the ports the manifest lists as down from the first
// poll must raise on every poll: each is enabled and described, so seed expects
// it up without having seen it up.
func downDetections(down []packPort) []expectedDetection {
	want := make([]expectedDetection, 0, len(down))
	for _, port := range down {
		want = append(want, expectedDetection{
			Def: snmpanomaly.DefInterfaceDown, Subject: port.Device + "/" + port.Interface, Fault: "holds down",
		})
	}
	return want
}

// firstPollDetections is what the pack's own findings make the baseline poll
// detect: a half-duplex port is the port's configuration, read from its first
// poll, while every counter finding needs two polls to rate.
func firstPollDetections(authored []packFinding) []expectedDetection {
	var want []expectedDetection
	for _, f := range authored {
		if d, ok := f.detection(); ok && f.Type == "half_duplex" {
			want = append(want, d)
		}
	}
	return want
}

// packDetections is what the pack's polls must detect: the topology change
// NIAC signals, and each of the pack's own findings the rules see.
func packDetections(change packSTPChange, authored []packFinding) []expectedDetection {
	want := []expectedDetection{{
		Def: snmpanomaly.DefSTPTopologyChange, Subject: change.Device, Fault: "signalled a topology change on",
	}}
	for _, f := range authored {
		if d, ok := f.detection(); ok {
			want = append(want, d)
		}
	}
	return want
}

// packPoELoss is the PSE port the harness has NIAC cut power to, in a timeline
// of its own that starts with the link fault and restores power Seconds later:
// the access switch, the port, and the powered device behind it, which loses
// its link with its power. Device is empty for a pack with no powered port to
// cut.
type packPoELoss struct {
	Device    string `json:"device"`
	Interface string `json:"interface"`
	Powered   string `json:"powered"`
	Seconds   int    `json:"seconds"`
}

// poeAlertFindings takes the poe.power_lost alert the power cut explains out
// of raised and returns the rest. port is the PSE port number, which NIAC
// gives the port's ifIndex. The port's carrier going down with it is the SNMP
// anomaly snmp-interface-down (linkDownDetections).
func poeAlertFindings(loss packPoELoss, port int, raised []*alerts.Alert) ([]*alerts.Alert, []string) {
	if loss.Device == "" {
		return raised, nil
	}
	rest := make([]*alerts.Alert, 0, len(raised))
	lost := 0
	for _, alert := range raised {
		if alert.Source == loss.Device && alert.Rule == alerts.RulePoEPowerLost && poePort(alert) == port {
			lost++
			continue
		}
		rest = append(rest, alert)
	}
	return rest, countFinding(lost, alerts.RulePoEPowerLost, loss.Device+" "+loss.Interface, "cut the power on")
}

// poePort is the PSE port a poe.power_lost alert names; 0, which no port is,
// when its evidence does not decode.
func poePort(alert *alerts.Alert) int {
	var evidence alerts.PoEPowerLostEvidence
	if json.Unmarshal([]byte(alert.Metadata), &evidence) != nil {
		return 0
	}
	return evidence.Port
}

// poeClearFindings checks the poll after NIAC restored power: the port reads
// deliveringPower again, and nothing new was raised, because power coming back
// is not a fault and the loss must not be reported a second time.
func poeClearFindings(loss packPoELoss, port int, ports []poe.Port, raised []*alerts.Alert) []string {
	var findings []string
	switch i := slices.IndexFunc(ports, func(p poe.Port) bool { return p.Port == port }); {
	case i < 0:
		findings = append(findings, fmt.Sprintf("clear: %s serves no PSE row for port %d once NIAC restored power",
			loss.Device, port))
	case ports[i].DetectionStatus != poe.DetectionDeliveringPower:
		findings = append(findings, fmt.Sprintf("clear: %s %s reads detection status %d once NIAC restored power, "+
			"want deliveringPower(3)", loss.Device, loss.Interface, ports[i].DetectionStatus))
	}
	for _, alert := range raised {
		findings = append(findings, fmt.Sprintf("clear: %s on %s (%q) after NIAC restored power",
			alert.Rule, alert.Source, alert.Title))
	}
	return findings
}

// promiseWithout is a manifest promise less what one agent served in the
// baseline poll: the powered device is not polled while its power is cut.
func promiseWithout(promise packObservation, baseline []packResult, collector, agent string) packObservation {
	for _, result := range baseline {
		if result.Collector == collector && result.Agent == agent && result.Err == nil && result.Rows > 0 {
			promise.Devices--
			promise.Rows -= result.Rows
		}
	}
	return promise
}

// poeRecorder hands every observation on, keeping what the power-cut check
// reads: each agent's latest PSE ports, and its interfaces' ifIndex by name.
type poeRecorder struct {
	orchestrator.Publisher

	mu      sync.Mutex
	ports   map[string][]poe.Port
	ifIndex map[string]map[string]int
}

func newPoERecorder(next orchestrator.Publisher) *poeRecorder {
	return &poeRecorder{
		Publisher: next, ports: make(map[string][]poe.Port), ifIndex: make(map[string]map[string]int),
	}
}

func (r *poeRecorder) PublishPoE(ctx context.Context, obs poe.Observation) error {
	r.mu.Lock()
	r.ports[obs.TargetID] = obs.Ports
	r.mu.Unlock()
	return r.Publisher.PublishPoE(ctx, obs)
}

func (r *poeRecorder) PublishIfTable(ctx context.Context, obs iftable.Observation) error {
	byName := make(map[string]int, len(obs.Rows))
	for _, row := range obs.Rows {
		byName[row.IfName] = int(row.IfIndex)
	}
	r.mu.Lock()
	r.ifIndex[obs.TargetID] = byName
	r.mu.Unlock()
	return r.Publisher.PublishIfTable(ctx, obs)
}

// portOf is the ifIndex of an agent's interface, as its last interface table
// read named it.
func (r *poeRecorder) portOf(agent, iface string) (int, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	index, ok := r.ifIndex[agent][iface]
	return index, ok
}

// portsOf is an agent's PSE ports, as its last poe read found them.
func (r *poeRecorder) portsOf(agent string) []poe.Port {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ports[agent]
}
