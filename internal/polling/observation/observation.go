// Package observation holds the domain types for SNMP observations.
// These are the row-level types that flow from the snmp_observations
// table through the polling pipeline into the topology reconcilers
// and alert pipelines.
//
// This package is a pure-types leaf: it imports nothing from
// internal/database or any other infrastructure package, so callers
// (topology reconcilers, alert pipelines) can depend on it without
// taking a persistence dependency.
package observation

import "time"

// SNMPObservation is one row of snmp_observations. PayloadJSON
// carries the typed collector Observation struct serialized as JSON
// — callers decode it back into the kind-specific shape they own.
type SNMPObservation struct {
	ID          int64
	ClientID    string
	TargetID    string
	Kind        string
	ObservedAt  time.Time
	PayloadJSON string
	IngestedAt  time.Time
}

// RetentionDays is how long raw observations are kept, whatever the
// operator's retention window (D-SEED-160). Each poll stores a full snapshot
// of every collector's table, and nothing reads history: the topology
// reconcilers and the alert pipeline read past their own high-water marks,
// the start-up replay and IP-SLA read the latest per target. Under the
// 90-day window a 90-device site (614 interfaces) grew the table by about
// 0.7 GB a day; two days bounds it at roughly 15 MB per polled device.
const RetentionDays = 2

// ListOptions selects one kind's observations at or after a lower bound,
// newest first. Build it with Since: a list with no bound walks the whole
// table for a kind that is rare (D-SEED-169), so there is no unbounded form.
// The zero ListOptions is not a query.
type ListOptions struct {
	kind  string
	since time.Time
	limit int
}

// Since lists kind's observations at or after highWater, at most limit of
// them. A zero or older high-water floors at now less RetentionDays: the
// purge has deleted anything older, so the floor loses nothing.
func Since(kind string, highWater, now time.Time, limit int) ListOptions {
	floor := now.AddDate(0, 0, -RetentionDays)
	if highWater.Before(floor) {
		highWater = floor
	}
	return ListOptions{kind: kind, since: highWater, limit: limit}
}

// storeLag bounds how long after its ObservedAt an observation can be stored: a
// collector stamps it before it walks the device's table. An hour is far past
// any walk, and still a small fraction of the retention window to list.
const storeLag = time.Hour

// AfterEmptyScan is the high-water mark to save when a list from highWater,
// run at now, found nothing. Left where it was, the mark of a kind no device
// reports would have every pass walk the whole retention window (seed#4371).
func AfterEmptyScan(highWater, now time.Time) time.Time {
	if mark := now.Add(-storeLag); mark.After(highWater) {
		return mark
	}
	return highWater
}

// Kind is the observation kind listed.
func (o ListOptions) Kind() string { return o.kind }

// Bound is the earliest observed_at listed; zero only for the zero ListOptions.
func (o ListOptions) Bound() time.Time { return o.since }

// Limit is the most rows listed; the repository applies its own default and cap.
func (o ListOptions) Limit() int { return o.limit }
