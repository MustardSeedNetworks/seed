package database

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/ipsla"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/sla"
)

// percentScale reads a 0..1 share as a percentage.
const percentScale = 100

// IPSLAOperations lists the IP-SLA operations of every polling target of
// clientID, from that target's most recent ip_sla observation. A target that
// was deleted, or never ran the ip_sla collector, contributes nothing.
func (r *MetricsRepository) IPSLAOperations(ctx context.Context, clientID string) ([]sla.Operation, error) {
	// Driven from the client's targets, so each is one seek on
	// idx_snmp_observations_latest whatever the table's size.
	rows, err := r.db.Query(ctx, `
		SELECT o.target_id, pt.name, o.observed_at, o.payload_json
		FROM polling_targets pt
		JOIN snmp_observations o ON o.id = (
			SELECT latest.id FROM snmp_observations latest
			WHERE latest.client_id = pt.client_id AND latest.target_id = pt.id AND latest.kind = ?
			ORDER BY latest.observed_at DESC, latest.id DESC LIMIT 1
		)
		WHERE pt.client_id = ?
		ORDER BY pt.id
	`, sla.TargetKind, clientID)
	if err != nil {
		return nil, fmt.Errorf("query ip-sla operations: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []sla.Operation
	for rows.Next() {
		var targetID, targetName, stamp, payload string
		if scanErr := rows.Scan(&targetID, &targetName, &stamp, &payload); scanErr != nil {
			return nil, fmt.Errorf("scan ip-sla operations: %w", scanErr)
		}
		observedAt, parseErr := time.Parse(time.RFC3339Nano, stamp)
		if parseErr != nil {
			return nil, fmt.Errorf("parse ip-sla observation time %q: %w", stamp, parseErr)
		}
		var obs ipsla.Observation
		if jsonErr := json.Unmarshal([]byte(payload), &obs); jsonErr != nil {
			return nil, fmt.Errorf("decode ip-sla observation of %s: %w", targetID, jsonErr)
		}
		for _, op := range obs.Operations {
			out = append(out, sla.Operation{
				TargetID: targetID, TargetName: targetName, ObservedAt: observedAt, Operation: op,
			})
		}
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("ip-sla operations rows: %w", rowsErr)
	}
	return out, nil
}

// slaMetrics are the points a run can carry.
func slaMetrics() []string {
	return []string{sla.MetricCompleted, sla.MetricRTT, sla.MetricJitter, sla.MetricLoss, sla.MetricMOS}
}

// IPSLARuns reads the runs RecordSLAResults stored for one operation of
// clientID in (from, to], oldest first. Hours whose runs are gone but were
// rolled up come first, one entry an hour.
func (r *MetricsRepository) IPSLARuns(
	ctx context.Context, clientID, targetID string, index int, from, to time.Time,
) ([]sla.Run, error) {
	key := slaKey(targetID, index)
	runs, err := samplesByTime(ctx, r.db, clientID, sla.TargetKind, key, from, to,
		func(at time.Time) sla.Run { return sla.Run{At: at, Runs: 1} }, setRun)
	if err != nil {
		return nil, fmt.Errorf("query ip-sla runs: %w", err)
	}
	var first time.Time
	if len(runs) > 0 {
		first = runs[0].At
	}
	hours, err := r.db.hoursBeforeSamples(ctx, clientID, metricHours{
		kind: sla.TargetKind, target: key, metrics: slaMetrics(), from: from, to: to,
	}, first)
	if err != nil {
		return nil, fmt.Errorf("query ip-sla runs: %w", err)
	}
	var rolledUp []sla.Run
	for _, h := range hours {
		at := h.start.Add(hourMiddle)
		if n := len(rolledUp); n == 0 || !rolledUp[n-1].At.Equal(at) {
			rolledUp = append(rolledUp, sla.Run{At: at})
		}
		run := &rolledUp[len(rolledUp)-1]
		run.Runs = max(run.Runs, h.samples)
		setRun(run, h.metric, h.mean)
	}
	return append(rolledUp, runs...), nil
}

// slaKey is the target_id RecordSLAResults keys an operation's points by.
func slaKey(targetID string, index int) string {
	return targetID + "/" + strconv.Itoa(index)
}

// setRun files one stored point under its field. ip_sla_completed is stored
// as 0 or 1 and read as a percentage.
func setRun(r *sla.Run, metric string, v float64) {
	switch metric {
	case sla.MetricCompleted:
		r.CompletedPct = v * percentScale
	case sla.MetricRTT:
		r.RTTMs = &v
	case sla.MetricJitter:
		r.JitterMs = &v
	case sla.MetricLoss:
		r.LossPct = &v
	case sla.MetricMOS:
		r.MOS = &v
	}
}
