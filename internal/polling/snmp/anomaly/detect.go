package snmpanomaly

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/hostresources"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/iftable"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/stp"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/sysinfo"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/ifrate"
)

// UtilizationPercent is the share of a port's line rate, in either direction,
// at which DefHighUtilization is raised.
const UtilizationPercent = 80.0

// Thresholds. Rates are per minute, the unit a field tester reads.
const (
	errorsPerMinute   = 10.0
	fcsPerMinute      = 10.0
	discardsPerMinute = 30.0
	highPercent       = 85.0
	criticalPercent   = 95.0
	secondsPerMinute  = 60.0
	percentScale      = 100.0
	// uptimeWrapMargin is how close to 2^32 ticks (about 497 days) a previous
	// uptime must be for a smaller one to read as the counter wrapping rather
	// than a restart: one hour of ticks.
	uptimeWrapMargin = 360_000
	maxTimeTicks     = 1<<32 - 1
	ifAdminUp        = 1
	ifOperUp         = 1
)

// Evidence keys. "finding" is the instance line the UI shows: what was
// measured against what threshold, in words.
const (
	EvidenceFinding   = anomaly.EvidenceFinding
	EvidenceDevice    = anomaly.EvidenceDevice
	EvidenceTarget    = anomaly.EvidenceTarget
	EvidenceValue     = "value"
	EvidenceThreshold = "threshold"
)

// Detector turns the poller's observations into anomaly detections. It keeps
// per-target state (the device's name, its last uptime and topology-change
// count) so the rules that need a previous poll can compare, and it is safe for
// concurrent use: the poller runs targets in parallel. The first observation of
// a target after a restart only sets that state, except for the ports seen up,
// which [Producer] primes from the stored polls.
type Detector struct {
	mu         sync.Mutex
	names      map[string]string
	uptime     map[string]uint32
	topChanges map[string]uint32
	portStates map[string]map[int]int
	// seenUp holds the interface subjects ever read operationally up. It is
	// sticky: a port that went down stays expected up until it comes back.
	seenUp map[string]struct{}
}

// NewDetector returns a Detector with no remembered state.
func NewDetector() *Detector {
	return &Detector{
		names:      make(map[string]string),
		uptime:     make(map[string]uint32),
		topChanges: make(map[string]uint32),
		portStates: make(map[string]map[int]int),
		seenUp:     make(map[string]struct{}),
	}
}

// MarkSeenUp records that the interface subject has been read up, so a later
// poll that reads it down raises [DefInterfaceDown] whatever its label.
func (d *Detector) MarkSeenUp(subjectID string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.seenUp[subjectID] = struct{}{}
}

// expectedUp records the ports of obs that are up and reports which subjects
// the down rule judges: those seen up, by this poll or an earlier one.
func (d *Detector) expectedUp(obs iftable.Observation) map[string]bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	seen := make(map[string]bool, len(obs.Rows))
	for _, row := range obs.Rows {
		id := InterfaceSubject(obs.TargetID, row).ID
		if row.IfOper == ifOperUp {
			d.seenUp[id] = struct{}{}
		}
		_, seen[id] = d.seenUp[id]
	}
	return seen
}

func (d *Detector) device(targetID string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if name := d.names[targetID]; name != "" {
		return name
	}
	return targetID
}

func (d *Detector) detection(
	def string, subject anomaly.SubjectRef, targetID, finding string, sev anomaly.Severity, extra map[string]string,
) anomaly.Detection {
	ev := map[string]string{
		EvidenceFinding: finding,
		EvidenceDevice:  d.device(targetID),
		EvidenceTarget:  targetID,
	}
	maps.Copy(ev, extra)
	return anomaly.Detection{DefKey: def, Subject: subject, Severity: sev, Evidence: ev}
}

// SysInfo records the device's name and raises a restart when its uptime went
// backwards since the previous poll, unless the previous uptime was close
// enough to 2^32 ticks that the counter wrapped.
func (d *Detector) SysInfo(obs sysinfo.Observation) []anomaly.Detection {
	d.mu.Lock()
	if obs.SysName != "" {
		d.names[obs.TargetID] = obs.SysName
	}
	prev, seen := d.uptime[obs.TargetID]
	d.uptime[obs.TargetID] = obs.SysUpTimeTicks
	d.mu.Unlock()

	if !seen || obs.SysUpTimeTicks >= prev || prev > maxTimeTicks-uptimeWrapMargin {
		return nil
	}
	finding := fmt.Sprintf("Uptime fell from %s to %s between polls.",
		ticks(prev), ticks(obs.SysUpTimeTicks))
	return []anomaly.Detection{d.detection(DefDeviceRebooted,
		anomaly.SubjectRef{Kind: anomaly.SubjectDevice, ID: obs.TargetID}, obs.TargetID, finding, "",
		map[string]string{"previousUptime": ticks(prev), "uptime": ticks(obs.SysUpTimeTicks)})}
}

// ticks renders hundredths of a second as a duration, to the second.
func ticks(t uint32) string {
	return (time.Duration(t) * 10 * time.Millisecond).Truncate(time.Second).String()
}

// IfTable raises the interface rules from the rates the poller computed for
// this observation (the same [ifrate.Rater] output it stores), and the
// half-duplex and down rules from the rows themselves: duplex and link are
// states, not rates. The rate rules judge only ports that are operationally
// up: a down port has no traffic to lose.
func (d *Detector) IfTable(obs iftable.Observation, rates []ifrate.Rate) []anomaly.Detection {
	seenUp := d.expectedUp(obs)
	rows := make(map[uint32]iftable.Row, len(obs.Rows))
	for _, row := range obs.Rows {
		rows[row.IfIndex] = row
	}
	var out []anomaly.Detection
	for _, row := range obs.Rows {
		port, subject := portName(row), InterfaceSubject(obs.TargetID, row)
		switch {
		case row.IfOper == ifOperUp && row.Duplex == iftable.DuplexHalf:
			out = append(out, d.detection(DefHalfDuplex, subject,
				obs.TargetID, port+": the port runs half duplex.", "",
				map[string]string{"duplex": row.Duplex.String()}))
		case row.IfAdmin == ifAdminUp && row.IfOper != ifOperUp &&
			(seenUp[subject.ID] || strings.TrimSpace(row.IfAlias) != ""):
			out = append(out, d.interfaceDown(obs.TargetID, port, subject, row))
		}
	}
	for _, rate := range rates {
		row, ok := rows[rate.IfIndex]
		if !ok || row.IfOper != ifOperUp {
			continue
		}
		out = append(out, d.interfaceRules(obs.TargetID, portName(row), InterfaceSubject(obs.TargetID, row), rate)...)
	}
	return out
}

func (d *Detector) interfaceDown(targetID, port string, subject anomaly.SubjectRef, row iftable.Row) anomaly.Detection {
	finding := fmt.Sprintf("%s: administratively up, operationally %s.", port, operStatusName(row.IfOper))
	if alias := strings.TrimSpace(row.IfAlias); alias != "" {
		finding = fmt.Sprintf("%s (%s): administratively up, operationally %s.",
			port, alias, operStatusName(row.IfOper))
	}
	return d.detection(DefInterfaceDown, subject, targetID, finding, "", map[string]string{
		alerts.EvidenceIfIndex:      strconv.FormatUint(uint64(row.IfIndex), 10),
		alerts.EvidenceIfName:       port,
		alerts.EvidenceIfOperStatus: strconv.Itoa(row.IfOper),
	})
}

// Recovered reports the interface subjects of obs whose [DefInterfaceDown]
// no longer holds: ports read up, and ports shut down on purpose.
func Recovered(obs iftable.Observation) []anomaly.SubjectRef {
	var out []anomaly.SubjectRef
	for _, row := range obs.Rows {
		if row.IfOper == ifOperUp || row.IfAdmin != ifAdminUp {
			out = append(out, InterfaceSubject(obs.TargetID, row))
		}
	}
	return out
}

// InterfaceSubject is the subject every interface rule raises on: the target
// and the port's name.
func InterfaceSubject(targetID string, row iftable.Row) anomaly.SubjectRef {
	return anomaly.SubjectRef{Kind: anomaly.SubjectInterface, ID: targetID + "/" + portName(row)}
}

// operStatusName is the RFC 2863 ifOperStatus label.
func operStatusName(status int) string {
	const firstStatus = 1
	names := []string{"up", "down", "testing", "unknown", "dormant", "notPresent", "lowerLayerDown"}
	if i := status - firstStatus; i >= 0 && i < len(names) {
		return names[i]
	}
	return "status " + strconv.Itoa(status)
}

func portName(row iftable.Row) string {
	switch {
	case row.IfName != "":
		return row.IfName
	case row.IfDescr != "":
		return row.IfDescr
	default:
		return "ifIndex " + strconv.FormatUint(uint64(row.IfIndex), 10)
	}
}

func (d *Detector) interfaceRules(
	targetID, port string, subject anomaly.SubjectRef, rate ifrate.Rate,
) []anomaly.Detection {
	var out []anomaly.Detection
	fcs := rate.EtherLike[ifrate.MetricDot3FCSErrors] * secondsPerMinute
	// An FCS error is also counted in ifInErrors (RFC 3635 §3.2.7). It is
	// raised as its own finding, so it is taken out of the generic one.
	inErrors := max(rate.InErrors*secondsPerMinute-fcs, 0)
	outErrors := rate.OutErrors * secondsPerMinute
	if inErrors+outErrors >= errorsPerMinute {
		out = append(out, d.detection(DefInterfaceErrors, subject, targetID,
			fmt.Sprintf("%s: %.0f receive and %.0f transmit errors a minute, threshold %.0f.",
				port, inErrors, outErrors, errorsPerMinute), "",
			perMinute(inErrors+outErrors, errorsPerMinute)))
	}
	if fcs >= fcsPerMinute {
		out = append(out, d.detection(DefFCSErrors, subject, targetID,
			fmt.Sprintf("%s: %.0f FCS errors a minute, threshold %.0f.", port, fcs, fcsPerMinute), "",
			perMinute(fcs, fcsPerMinute)))
	}
	inDiscards, outDiscards := rate.InDiscards*secondsPerMinute, rate.OutDiscards*secondsPerMinute
	if inDiscards+outDiscards >= discardsPerMinute {
		out = append(out, d.detection(DefPacketDiscards, subject, targetID,
			fmt.Sprintf("%s: %.0f receive and %.0f transmit discards a minute, threshold %.0f.",
				port, inDiscards, outDiscards, discardsPerMinute), "",
			perMinute(inDiscards+outDiscards, discardsPerMinute)))
	}
	if u := utilization(rate); u != nil {
		peak := max(u.In, u.Out)
		if peak >= UtilizationPercent {
			out = append(out, d.detection(DefHighUtilization, subject, targetID,
				fmt.Sprintf("%s: %.0f%% in, %.0f%% out of line rate, threshold %.0f%%.",
					port, u.In, u.Out, UtilizationPercent), percentSeverity(peak),
				percent(peak, UtilizationPercent)))
		}
	}
	return out
}

func utilization(rate ifrate.Rate) *ifrate.Utilization {
	if rate.Octets == nil {
		return nil
	}
	return rate.Octets.Utilization
}

func perMinute(value, threshold float64) map[string]string {
	return map[string]string{
		EvidenceValue:     strconv.FormatFloat(value, 'f', 0, 64) + "/min",
		EvidenceThreshold: strconv.FormatFloat(threshold, 'f', 0, 64) + "/min",
	}
}

func percent(value, threshold float64) map[string]string {
	return map[string]string{
		EvidenceValue:     strconv.FormatFloat(value, 'f', 1, 64) + "%",
		EvidenceThreshold: strconv.FormatFloat(threshold, 'f', 0, 64) + "%",
	}
}

// percentSeverity escalates a percentage finding to critical once it reaches
// criticalPercent; below that the catalog default applies.
func percentSeverity(p float64) anomaly.Severity {
	if p >= criticalPercent {
		return anomaly.SeverityCritical
	}
	return ""
}

// HostResources raises high CPU (the average of the processor rows), high
// memory (each RAM row) and high disk (each fixed-disk row).
func (d *Detector) HostResources(obs hostresources.Observation) []anomaly.Detection {
	var out []anomaly.Detection
	device := anomaly.SubjectRef{Kind: anomaly.SubjectDevice, ID: obs.TargetID}
	if n := len(obs.Processors); n > 0 {
		total := 0
		for _, p := range obs.Processors {
			total += p.LoadPct
		}
		load := float64(total) / float64(n)
		if load >= highPercent {
			out = append(out, d.detection(DefHighCPU, device, obs.TargetID,
				fmt.Sprintf("CPU load %.0f%% across %d processors, threshold %.0f%%.", load, n, highPercent),
				percentSeverity(load), percent(load, highPercent)))
		}
	}
	reclaimable := reclaimableBytes(obs.Storage)
	for _, st := range obs.Storage {
		def, ok := storageDef(st.TypeOID)
		if !ok || st.SizeBytes == 0 {
			continue
		}
		usedBytes := st.UsedBytes
		if def == DefHighMemory && usedBytes >= reclaimable {
			usedBytes -= reclaimable
		}
		used := percentScale * float64(usedBytes) / float64(st.SizeBytes)
		if used < highPercent {
			continue
		}
		subject := anomaly.SubjectRef{
			Kind: anomaly.SubjectDevice,
			ID:   obs.TargetID + "/storage/" + strconv.FormatUint(uint64(st.Index), 10),
		}
		out = append(out, d.detection(def, subject, obs.TargetID,
			fmt.Sprintf("%s %.1f%% used of %s, threshold %.0f%%.",
				st.Description, used, bytes(st.SizeBytes), highPercent),
			percentSeverity(used), percent(used, highPercent)))
	}
	return out
}

// net-snmp's Linux agent names the "other" rows that hold the kernel's
// buffers and page cache (memory/hr_storage.c).
const (
	netSNMPBuffersDescr = "Memory buffers"
	netSNMPCachedDescr  = "Cached memory"
)

// reclaimableBytes is the memory a net-snmp agent counts as used in its
// "Physical memory" and "Virtual memory" rows but the kernel hands back on
// demand: buffers plus page cache. The memory rule judges what processes
// hold, so it takes this back out. An agent whose used figure is smaller
// than this already leaves it out, and the caller judges that figure as is.
func reclaimableBytes(storage []hostresources.Storage) uint64 {
	var total uint64
	for _, st := range storage {
		if st.TypeOID != hostresources.StorageTypeOther {
			continue
		}
		if st.Description == netSNMPBuffersDescr || st.Description == netSNMPCachedDescr {
			total += st.UsedBytes
		}
	}
	return total
}

// storageDef maps an hrStorage row to the rule that judges it. RAM and
// virtual memory are memory; fixed disks, flash, RAM disks and network disks
// are volumes the device writes to. Removable, floppy and compact-disc rows
// are left out: read-only or loaded media read full by design. So are "other"
// rows, which agents use for kernel accounting (net-snmp's memory buffers,
// cached and shared memory) that runs near full on a healthy host.
func storageDef(typeOID string) (string, bool) {
	switch typeOID {
	case hostresources.StorageTypeRAM, hostresources.StorageTypeVirtualMemory:
		return DefHighMemory, true
	case hostresources.StorageTypeFixedDisk, hostresources.StorageTypeFlashMemory,
		hostresources.StorageTypeRAMDisk, hostresources.StorageTypeNetworkDisk:
		return DefHighDisk, true
	default:
		return "", false
	}
}

func bytes(n uint64) string {
	const gib = 1 << 30
	return strconv.FormatFloat(float64(n)/gib, 'f', 1, 64) + " GiB"
}

// STP raises a topology change when dot1dStpTopChanges advanced since the
// previous poll, with the local ports whose dot1dStpPortState changed
// meanwhile; none means the change was learned from elsewhere in the tree. A
// smaller count means the bridge restarted, which the uptime rule reports; it
// only resets the baseline here.
func (d *Detector) STP(obs stp.Observation) []anomaly.Detection {
	states := make(map[int]int, len(obs.Ports))
	for _, p := range obs.Ports {
		states[p.Port] = p.State
	}
	d.mu.Lock()
	prev, seen := d.topChanges[obs.TargetID]
	prevStates := d.portStates[obs.TargetID]
	d.topChanges[obs.TargetID] = obs.TopologyChanges
	d.portStates[obs.TargetID] = states
	d.mu.Unlock()

	if !seen || obs.TopologyChanges <= prev {
		return nil
	}
	changes := obs.TopologyChanges - prev
	root := obs.Root.String()
	moved := portTransitions(obs.Ports, prevStates)
	where := "No local port changed state, so the change came from elsewhere in the tree."
	if moved != "" {
		where = "Local ports that changed state: " + moved + "."
	}
	return []anomaly.Detection{d.detection(DefSTPTopologyChange,
		anomaly.SubjectRef{Kind: anomaly.SubjectDevice, ID: obs.TargetID}, obs.TargetID,
		fmt.Sprintf("%d topology change(s) since the last poll; root bridge %s. %s", changes, root, where), "",
		map[string]string{
			EvidenceValue: strconv.FormatUint(uint64(changes), 10), "rootBridge": root, "portTransitions": moved,
		})}
}

// portTransitions renders the ports whose state differs from the previous
// poll, in port order: "2 (ifIndex 10002) forwarding to blocking".
func portTransitions(ports []stp.Port, prev map[int]int) string {
	var moved []string
	for _, p := range slices.SortedFunc(slices.Values(ports), func(a, b stp.Port) int { return a.Port - b.Port }) {
		if from, known := prev[p.Port]; known && from != p.State {
			moved = append(moved, fmt.Sprintf("%d (ifIndex %d) %s to %s",
				p.Port, p.IfIndex, portStateName(from), portStateName(p.State)))
		}
	}
	return strings.Join(moved, "; ")
}

// portStateName is the BRIDGE-MIB dot1dStpPortState label.
func portStateName(state int) string {
	switch state {
	case stp.StateDisabled:
		return "disabled"
	case stp.StateBlocking:
		return "blocking"
	case stp.StateListening:
		return "listening"
	case stp.StateLearning:
		return "learning"
	case stp.StateForwarding:
		return "forwarding"
	case stp.StateBroken:
		return "broken"
	default:
		return "state " + strconv.Itoa(state)
	}
}
