package iftable

import "github.com/MustardSeedNetworks/seed/internal/timeseries/ifrate"

// RateSnapshot is the observation as the interface rater reads it: each row's
// counters, with the dot3StatsTable counters renamed to the rate metrics they
// feed. The poller's rating sink and the SNMP anomaly rules rate the same
// snapshot, so they agree on what a counter delta is.
func (obs Observation) RateSnapshot() ifrate.Snapshot {
	readings := make([]ifrate.Reading, len(obs.Rows))
	for i, row := range obs.Rows {
		c := row.Counters
		readings[i] = ifrate.Reading{
			IfIndex:       row.IfIndex,
			IfType:        row.IfType,
			InOctets:      c.InOctets,
			OutOctets:     c.OutOctets,
			WideOctets:    c.HCOctets,
			InErrors:      c.InErrors,
			OutErrors:     c.OutErrors,
			InDiscards:    c.InDiscards,
			OutDiscards:   c.OutDiscards,
			Discontinuity: c.Discontinuity,
			EtherLike:     etherLikeReading(c.EtherLike),
			SpeedBps:      row.SpeedBps,
		}
	}
	return ifrate.Snapshot{
		ClientID:  obs.ClientID,
		TargetID:  obs.TargetID,
		At:        obs.ObservedAt,
		SysUpTime: obs.SysUpTime,
		Readings:  readings,
	}
}

// etherLikeReading renames the collector's dot3StatsTable counters to the
// rate metrics they feed.
func etherLikeReading(counters map[string]uint64) map[string]uint64 {
	if counters == nil {
		return nil
	}
	out := make(map[string]uint64, len(counters))
	for name, value := range counters {
		if metric := etherLikeMetric(name); metric != "" {
			out[metric] = value
		}
	}
	return out
}

func etherLikeMetric(name string) string {
	switch name {
	case Dot3AlignmentErrors:
		return ifrate.MetricDot3AlignmentErrors
	case Dot3FCSErrors:
		return ifrate.MetricDot3FCSErrors
	case Dot3SingleCollisionFrames:
		return ifrate.MetricDot3SingleCollisionFrames
	case Dot3MultipleCollisionFrames:
		return ifrate.MetricDot3MultipleCollisionFrames
	case Dot3SQETestErrors:
		return ifrate.MetricDot3SQETestErrors
	case Dot3DeferredTransmissions:
		return ifrate.MetricDot3DeferredTransmissions
	case Dot3LateCollisions:
		return ifrate.MetricDot3LateCollisions
	case Dot3ExcessiveCollisions:
		return ifrate.MetricDot3ExcessiveCollisions
	case Dot3InternalMacTransmitErrors:
		return ifrate.MetricDot3InternalMacTransmitErrors
	case Dot3CarrierSenseErrors:
		return ifrate.MetricDot3CarrierSenseErrors
	case Dot3FrameTooLongs:
		return ifrate.MetricDot3FrameTooLongs
	case Dot3InternalMacReceiveErrors:
		return ifrate.MetricDot3InternalMacReceiveErrors
	case Dot3SymbolErrors:
		return ifrate.MetricDot3SymbolErrors
	default:
		return ""
	}
}
