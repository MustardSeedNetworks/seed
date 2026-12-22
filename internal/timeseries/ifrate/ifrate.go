// Package ifrate turns successive interface counter readings into
// per-second rates. SNMP counters are cumulative: a single reading says
// nothing about current traffic, and the difference between two readings
// is only a rate when nothing reset the counters in between.
//
// A Rater remembers the previous reading per target and interface. A pair
// of readings yields no rate when the agent restarted (sysUpTime went
// backwards), when the interface's counters were cleared
// (ifCounterDiscontinuityTime changed), or when the agent switched between
// 32-bit and 64-bit octet counters. A smaller 32-bit octet value with none
// of those is one wrap through 2^32; a smaller 64-bit value is a reset, since
// a Counter64 does not wrap in practice, and so is a smaller error, discard
// or EtherLike value, which would need 2^32 events in one interval to wrap.
// Every skipped pair re-baselines, so
// the next reading rates normally. The EtherLike-MIB counters an Ethernet
// interface carries follow the same rules (ADR-0033).
//
// With the interface's line rate known, the octet rates also yield
// utilization, and the line rate bounds them: a rate above it is a counter
// reset rather than traffic, and a 32-bit octet counter on a link fast
// enough to wrap more than once per interval is not rated at all.
package ifrate

import (
	"context"
	"maps"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/protocols/snmp"
)

// TargetKind is the metrics target_kind of an interface rate. Its
// target_id is "<polling target ID>/<ifIndex>".
const TargetKind = "snmp_interface"

// Metric types and units of the six rates a Rate carries.
const (
	MetricInOctets    = "if_in_octets"
	MetricOutOctets   = "if_out_octets"
	MetricInErrors    = "if_in_errors"
	MetricOutErrors   = "if_out_errors"
	MetricInDiscards  = "if_in_discards"
	MetricOutDiscards = "if_out_discards"

	UnitOctets  = "octets/s"
	UnitPackets = "packets/s"
)

// Metric types and unit of an interface's utilization: each direction's
// octet rate as a percentage of the line rate (ADR-0033 §5).
const (
	MetricInUtilization  = "if_in_utilization"
	MetricOutUtilization = "if_out_utilization"

	UnitPercent = "percent"
)

// lineRateSlack is how far above line rate a measured octet rate may read
// and still count as traffic. Each poll's interval is timed from when the
// collector started the poll, not from when the agent read the counters, so
// a poll whose walks ran slower than the last one's stretches the counted
// bytes over a shorter measured interval.
const lineRateSlack = 1.10

const (
	bitsPerOctet = 8
	fullPercent  = 100
)

// Metric types of the EtherLike-MIB dot3StatsTable rates (RFC 3635). Most
// count frames; SQE test errors, carrier sense errors, late collisions and
// symbol errors count line events that are not frames.
const (
	MetricDot3AlignmentErrors           = "dot3_alignment_errors"
	MetricDot3FCSErrors                 = "dot3_fcs_errors"
	MetricDot3SingleCollisionFrames     = "dot3_single_collision_frames"
	MetricDot3MultipleCollisionFrames   = "dot3_multiple_collision_frames"
	MetricDot3SQETestErrors             = "dot3_sqe_test_errors"
	MetricDot3DeferredTransmissions     = "dot3_deferred_transmissions"
	MetricDot3LateCollisions            = "dot3_late_collisions"
	MetricDot3ExcessiveCollisions       = "dot3_excessive_collisions"
	MetricDot3InternalMacTransmitErrors = "dot3_internal_mac_transmit_errors"
	MetricDot3CarrierSenseErrors        = "dot3_carrier_sense_errors"
	MetricDot3FrameTooLongs             = "dot3_frame_too_longs"
	MetricDot3InternalMacReceiveErrors  = "dot3_internal_mac_receive_errors"
	MetricDot3SymbolErrors              = "dot3_symbol_errors"

	UnitFrames = "frames/s"
	UnitEvents = "events/s"
)

// etherLikeUnit is the unit of an EtherLike rate metric.
func etherLikeUnit(metric string) string {
	switch metric {
	case MetricDot3SQETestErrors, MetricDot3LateCollisions,
		MetricDot3CarrierSenseErrors, MetricDot3SymbolErrors:
		return UnitEvents
	default:
		return UnitFrames
	}
}

// Reading is one interface's cumulative counters at one poll. Octet
// counters are 64-bit when WideOctets is set and 32-bit otherwise; errors
// and discards are always Counter32. Discontinuity is the interface's
// ifCounterDiscontinuityTime. EtherLike maps an EtherLike metric type to
// its Counter32 and holds only the counters the agent served; it is nil for
// an interface that is not Ethernet. SpeedBps is the line rate, 0 when the
// agent does not report one. IfType is the IANAifType; an interface with no
// physical line (see [lineRateBps]) is rated without a line rate whatever
// SpeedBps says.
type Reading struct {
	IfIndex       uint32
	IfType        uint32
	InOctets      uint64
	OutOctets     uint64
	WideOctets    bool
	InErrors      uint64
	OutErrors     uint64
	InDiscards    uint64
	OutDiscards   uint64
	Discontinuity uint32
	EtherLike     map[string]uint64
	SpeedBps      uint64
}

// Snapshot is every interface reading of one target at one poll.
// SysUpTime is nil when the agent did not report it; such a snapshot
// cannot be told apart from a restart, so it yields no rates and clears
// what the Rater remembered for the target.
type Snapshot struct {
	ClientID  string
	TargetID  string
	At        time.Time
	SysUpTime *uint32
	Readings  []Reading
}

// Rate is one interface's per-second counter rates over the interval
// ending at At. EtherLike holds a rate for each EtherLike counter served in
// both readings, keyed by metric type. Octets is nil when the octet
// counters cannot be rated (see [Octets]).
type Rate struct {
	ClientID    string
	TargetID    string
	IfIndex     uint32
	At          time.Time
	Octets      *Octets
	InErrors    float64
	OutErrors   float64
	InDiscards  float64
	OutDiscards float64
	EtherLike   map[string]float64
}

// Octets is an interface's octet rates in each direction. A Rate carries
// none for a 32-bit octet counter whose line rate could wrap it more than
// once in the interval, since the delta would then be silently low.
// Utilization is nil when the line rate is unknown.
type Octets struct {
	In          float64
	Out         float64
	Utilization *Utilization
}

// Utilization is each direction's octet rate as a percentage of the line
// rate, capped at 100. A link is taken to be full duplex: each direction is
// measured against the whole line rate, never their sum (ADR-0033 §5).
type Utilization struct {
	In  float64
	Out float64
}

// Point is one metric value of a Rate.
type Point struct {
	Type  string
	Unit  string
	Value float64
}

// Points lists the interface rates in a fixed order, octets and
// utilization first when rated, then the EtherLike rates sorted by metric
// type.
func (r Rate) Points() []Point {
	var points []Point
	if o := r.Octets; o != nil {
		points = append(points,
			Point{MetricInOctets, UnitOctets, o.In},
			Point{MetricOutOctets, UnitOctets, o.Out})
		if u := o.Utilization; u != nil {
			points = append(points,
				Point{MetricInUtilization, UnitPercent, u.In},
				Point{MetricOutUtilization, UnitPercent, u.Out})
		}
	}
	points = append(points,
		Point{MetricInErrors, UnitPackets, r.InErrors},
		Point{MetricOutErrors, UnitPackets, r.OutErrors},
		Point{MetricInDiscards, UnitPackets, r.InDiscards},
		Point{MetricOutDiscards, UnitPackets, r.OutDiscards})
	for _, metric := range slices.Sorted(maps.Keys(r.EtherLike)) {
		points = append(points, Point{metric, etherLikeUnit(metric), r.EtherLike[metric]})
	}
	return points
}

// ErrorPeaks is the peak per-second rate of each of an interface's error
// and discard counters over a window, and how many polls were rated in it.
// Zero Polls means no rates were stored for the window.
type ErrorPeaks struct {
	Polls       int
	InErrors    float64
	OutErrors   float64
	InDiscards  float64
	OutDiscards float64
}

// Store persists rates.
type Store interface {
	RecordInterfaceRates(ctx context.Context, rates []Rate) error
}

// Rater computes rates between each target's successive snapshots. It is
// safe for concurrent use. State lives in memory, so the first snapshot of
// a target after a restart only sets the baseline.
type Rater struct {
	mu   sync.Mutex
	last map[string]baseline
}

type baseline struct {
	at        time.Time
	sysUpTime uint32
	readings  map[uint32]Reading
}

// NewRater returns a Rater with no remembered readings.
func NewRater() *Rater {
	return &Rater{last: make(map[string]baseline)}
}

// Observe records snap as the target's baseline and returns the rates of
// every interface that also appeared in the previous snapshot, minus any
// whose counters were discontinuous between the two or ran faster than its
// line rate.
func (r *Rater) Observe(snap Snapshot) []Rate {
	r.mu.Lock()
	defer r.mu.Unlock()

	if snap.SysUpTime == nil {
		delete(r.last, snap.TargetID)
		return nil
	}
	prev, hadPrev := r.last[snap.TargetID]
	cur := baseline{at: snap.At, sysUpTime: *snap.SysUpTime, readings: make(map[uint32]Reading, len(snap.Readings))}
	for _, rd := range snap.Readings {
		cur.readings[rd.IfIndex] = rd
	}
	r.last[snap.TargetID] = cur

	seconds := snap.At.Sub(prev.at).Seconds()
	if !hadPrev || seconds <= 0 {
		return nil
	}
	var rates []Rate
	for _, rd := range snap.Readings {
		before, ok := prev.readings[rd.IfIndex]
		if !ok {
			continue
		}
		deltas, reason := counterDeltas(before, rd, prev.sysUpTime, cur.sysUpTime)
		var etherLike map[string]float64
		if reason == "" {
			etherLike, reason = etherLikeRates(before.EtherLike, rd.EtherLike, seconds)
		}
		var octets *Octets
		if reason == "" {
			octets, reason = octetRates(rd, deltas[0], deltas[1], seconds)
		}
		if reason != "" {
			logging.GetLogger().Debug("interface interval withheld",
				"target", snap.TargetID, "if_index", rd.IfIndex, "reason", reason)
			continue
		}
		rates = append(rates, Rate{
			ClientID:    snap.ClientID,
			TargetID:    snap.TargetID,
			IfIndex:     rd.IfIndex,
			At:          snap.At,
			Octets:      octets,
			InErrors:    float64(deltas[2]) / seconds,
			OutErrors:   float64(deltas[3]) / seconds,
			InDiscards:  float64(deltas[4]) / seconds,
			OutDiscards: float64(deltas[5]) / seconds,
			EtherLike:   etherLike,
		})
	}
	return rates
}

// Reasons an interface's interval is withheld rather than rated.
const (
	reasonRestart        = "agent restarted"
	reasonCleared        = "ifCounterDiscontinuityTime changed"
	reasonWidthChanged   = "octet counter width changed"
	reasonCounter64Down  = "64-bit octet counter went down"
	reasonCounter32Down  = "error, discard or EtherLike counter went down"
	reasonNotCounter32   = "EtherLike value is not a Counter32"
	reasonAboveLineRate  = "octet rate above line rate"
	reasonOctets32Broken = "32-bit octet counter is not a Counter32"
)

// counterDeltas returns how far each counter advanced, in Rate field
// order, or the reason the interval is withheld when any of them was
// discontinuous: one reset counter means the whole interface's counters
// restarted.
func counterDeltas(prev, cur Reading, prevUp, curUp uint32) ([6]uint64, string) {
	switch {
	case curUp < prevUp:
		return [6]uint64{}, reasonRestart
	case prev.Discontinuity != cur.Discontinuity:
		return [6]uint64{}, reasonCleared
	case prev.WideOctets != cur.WideOctets:
		return [6]uint64{}, reasonWidthChanged
	}
	var out [6]uint64
	var ok bool
	// A Counter64 moving at 100 Gb/s takes decades to wrap, so a smaller
	// 64-bit value is a reset rather than a wrap. A 32-bit octet counter on
	// a fast link wraps in minutes, so a smaller value is one wrap.
	for i, pair := range [2][2]uint64{{prev.InOctets, cur.InOctets}, {prev.OutOctets, cur.OutOctets}} {
		if cur.WideOctets {
			if out[i], ok = counterAdvance(pair[0], pair[1]); !ok {
				return [6]uint64{}, reasonCounter64Down
			}
		} else if out[i], ok = snmp.Counter32Delta(pair[0], pair[1], prevUp, curUp); !ok {
			return [6]uint64{}, reasonOctets32Broken
		}
	}
	// Errors and discards would need 2^32 events in one interval to wrap, so
	// a smaller value is a reset the agent did not signal (#3004): net-snmp
	// clears them with the interface and moves neither sysUpTime nor
	// ifCounterDiscontinuityTime. Rated as a wrap, 50 → 0 read as 4.29e9.
	for i, pair := range [4][2]uint64{
		{prev.InErrors, cur.InErrors},
		{prev.OutErrors, cur.OutErrors},
		{prev.InDiscards, cur.InDiscards},
		{prev.OutDiscards, cur.OutDiscards},
	} {
		if out[i+2], ok = counterAdvance(pair[0], pair[1]); !ok {
			return [6]uint64{}, reasonCounter32Down
		}
	}
	return out, ""
}

// counterAdvance is how far a counter that cannot wrap in one interval
// advanced, or false when it went down.
func counterAdvance(prev, cur uint64) (uint64, bool) {
	return cur - prev, cur >= prev
}

// etherLikeRates rates every EtherLike counter served in both readings. It
// runs after counterDeltas accepted the interval, so the restart and clear
// checks have passed. These count frames and line events, which cannot
// wrap a Counter32 in one interval, so a smaller value is a reset, as for
// the error counters, and the interface's whole interval is withheld.
func etherLikeRates(prev, cur map[string]uint64, seconds float64) (map[string]float64, string) {
	var rates map[string]float64
	for metric, c := range cur {
		p, ok := prev[metric]
		if !ok {
			continue
		}
		if p > math.MaxUint32 || c > math.MaxUint32 {
			return nil, reasonNotCounter32
		}
		d, ok := counterAdvance(p, c)
		if !ok {
			return nil, reasonCounter32Down
		}
		if rates == nil {
			rates = make(map[string]float64, len(cur))
		}
		rates[metric] = float64(d) / seconds
	}
	return rates, ""
}

// octetRates turns the octet deltas into rates and, with the line rate
// known, bounds them by it. It returns nil for a 32-bit counter the line
// could wrap more than once in the interval, and a reason when either
// direction ran faster than the line allows: no traffic can, so such a rate
// is a counter reset, and the interface's whole interval is withheld like
// any other discontinuity. That catches net-snmp's silent 2^32 jump (#3004)
// only where the jump exceeds what the line carries in the interval.
func octetRates(rd Reading, in, out uint64, seconds float64) (*Octets, string) {
	octets := &Octets{In: float64(in) / seconds, Out: float64(out) / seconds}
	lineOctets := lineRateBps(rd) / bitsPerOctet
	if lineOctets == 0 {
		return octets, ""
	}
	if !rd.WideOctets && lineOctets*seconds >= 1<<32 {
		return nil, ""
	}
	if octets.In > lineOctets*lineRateSlack || octets.Out > lineOctets*lineRateSlack {
		return nil, reasonAboveLineRate
	}
	octets.Utilization = &Utilization{
		In:  min(fullPercent*octets.In/lineOctets, fullPercent),
		Out: min(fullPercent*octets.Out/lineOctets, fullPercent),
	}
	return octets, ""
}

// IANAifType values of interfaces with no physical line. Their ifSpeed is a
// placeholder (Linux reports 10 Mb/s for lo), so it neither bounds a rate nor
// makes a utilization (#4155).
const (
	ifTypeSoftwareLoopback = 24
	ifTypePropVirtual      = 53
	ifTypeTunnel           = 131
)

// lineRateBps is the interface's line rate, or 0 when unknown. An agent
// that serves no ifHighSpeed reports a link faster than ifSpeed can hold
// as ifSpeed's maximum (RFC 2863 ifSpeed), which is a floor, not a rate.
func lineRateBps(rd Reading) float64 {
	switch {
	case rd.SpeedBps == math.MaxUint32:
		return 0
	case rd.IfType == ifTypeSoftwareLoopback, rd.IfType == ifTypePropVirtual, rd.IfType == ifTypeTunnel:
		return 0
	}
	return float64(rd.SpeedBps)
}
