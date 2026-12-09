package snmpanomaly

import (
	"fmt"
	"maps"
	"strconv"
	"sync"
	"time"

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

// Thresholds. Rates are per minute, the unit a field tester reads; the
// percentages match the observation alert pipeline's storage thresholds, so an
// alert and an anomaly about one device never disagree on what "high" is.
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
// a target after a restart only sets that state.
type Detector struct {
	mu         sync.Mutex
	names      map[string]string
	uptime     map[string]uint32
	topChanges map[string]uint32
}

// NewDetector returns a Detector with no remembered state.
func NewDetector() *Detector {
	return &Detector{
		names:      make(map[string]string),
		uptime:     make(map[string]uint32),
		topChanges: make(map[string]uint32),
	}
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
// this observation (the same [ifrate.Rater] output it stores). Only ports that
// are operationally up are judged: a down port has no traffic to lose.
func (d *Detector) IfTable(obs iftable.Observation, rates []ifrate.Rate) []anomaly.Detection {
	rows := make(map[uint32]iftable.Row, len(obs.Rows))
	for _, row := range obs.Rows {
		rows[row.IfIndex] = row
	}
	var out []anomaly.Detection
	for _, rate := range rates {
		row, ok := rows[rate.IfIndex]
		if !ok || row.IfOper != ifOperUp {
			continue
		}
		port := portName(row)
		subject := anomaly.SubjectRef{Kind: anomaly.SubjectInterface, ID: obs.TargetID + "/" + port}
		out = append(out, d.interfaceRules(obs.TargetID, port, subject, rate)...)
	}
	return out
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
	for _, st := range obs.Storage {
		def, ok := storageDef(st.TypeOID)
		if !ok || st.SizeBytes == 0 {
			continue
		}
		used := percentScale * float64(st.UsedBytes) / float64(st.SizeBytes)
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

func storageDef(typeOID string) (string, bool) {
	switch typeOID {
	case hostresources.StorageTypeRAM:
		return DefHighMemory, true
	case hostresources.StorageTypeFixedDisk:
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
// previous poll. A smaller count means the bridge restarted, which the uptime
// rule reports; it only resets the baseline here.
func (d *Detector) STP(obs stp.Observation) []anomaly.Detection {
	d.mu.Lock()
	prev, seen := d.topChanges[obs.TargetID]
	d.topChanges[obs.TargetID] = obs.TopologyChanges
	d.mu.Unlock()

	if !seen || obs.TopologyChanges <= prev {
		return nil
	}
	changes := obs.TopologyChanges - prev
	root := obs.Root.String()
	return []anomaly.Detection{d.detection(DefSTPTopologyChange,
		anomaly.SubjectRef{Kind: anomaly.SubjectDevice, ID: obs.TargetID}, obs.TargetID,
		fmt.Sprintf("%d topology change(s) since the last poll; root bridge %s.", changes, root), "",
		map[string]string{EvidenceValue: strconv.FormatUint(uint64(changes), 10), "rootBridge": root})}
}
