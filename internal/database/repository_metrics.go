package database

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/timeseries/ifrate"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/sla"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/telemetry"
)

// MetricsRepository provides operations for metrics data.
type MetricsRepository struct {
	db *DB
}

// metricPoint is one sample of one series.
type metricPoint struct {
	clientID, kind, targetID, metric, unit string
	at                                     time.Time
	value                                  float64
}

// record stores points in one transaction. A series is numbered by its first
// sample. A second sample of a series within one second replaces the first.
func (r *MetricsRepository) record(ctx context.Context, points []metricPoint) error {
	if len(points) == 0 {
		return nil
	}
	return r.db.withMeasurementTx(ctx, func(tx *sql.Tx) error {
		sample, err := tx.PrepareContext(ctx, `
			INSERT INTO metric_samples (series_id, ts, value)
			SELECT id, ?, ? FROM metric_series
			WHERE target_id = ? AND metric_type = ? AND target_kind = ? AND client_id = ?
			ON CONFLICT (series_id, ts) DO UPDATE SET value = excluded.value
		`)
		if err != nil {
			return fmt.Errorf("prepare sample insert: %w", err)
		}
		defer func() { _ = sample.Close() }()
		store := func(p metricPoint) (bool, error) {
			res, execErr := sample.ExecContext(ctx, p.at.Unix(), p.value, p.targetID, p.metric, p.kind, p.clientID)
			if execErr != nil {
				return false, fmt.Errorf("insert %s sample: %w", p.metric, execErr)
			}
			n, execErr := res.RowsAffected()
			return n > 0, execErr
		}
		for _, p := range points {
			stored, storeErr := store(p)
			if storeErr != nil {
				return storeErr
			}
			if stored {
				continue
			}
			if _, err = tx.ExecContext(ctx, `
				INSERT INTO metric_series (client_id, target_kind, target_id, metric_type, unit)
				VALUES (?, ?, ?, ?, ?)
			`, p.clientID, p.kind, p.targetID, p.metric, p.unit); err != nil {
				return fmt.Errorf("add series %s of %s: %w", p.metric, p.targetID, err)
			}
			if _, err = store(p); err != nil {
				return err
			}
		}
		return nil
	})
}

// RecordInterfaceRates stores each rate's points, keyed by client and by
// target_id "<polling target ID>/<ifIndex>": an ifName is only unique within
// one device.
func (r *MetricsRepository) RecordInterfaceRates(ctx context.Context, rates []ifrate.Rate) error {
	var points []metricPoint
	for _, rate := range rates {
		for _, pt := range rate.Points() {
			points = append(points, metricPoint{
				clientID: rate.ClientID, kind: ifrate.TargetKind, targetID: rateKey(rate.TargetID, rate.IfIndex),
				metric: pt.Type, unit: pt.Unit, at: rate.At, value: pt.Value,
			})
		}
	}
	return r.record(ctx, points)
}

// RecordSLAResults stores each result's points, keyed by client and by
// target_id "<polling target ID>/<operation index>".
func (r *MetricsRepository) RecordSLAResults(ctx context.Context, results []sla.Result) error {
	var points []metricPoint
	for _, result := range results {
		for _, pt := range result.Points {
			points = append(points, metricPoint{
				clientID: result.ClientID, kind: sla.TargetKind, targetID: slaKey(result.TargetID, result.Index),
				metric: pt.Type, unit: pt.Unit, at: result.At, value: pt.Value,
			})
		}
	}
	return r.record(ctx, points)
}

// RecordTelemetry stores one telemetry sample's points, keyed by
// target_id = the interface name.
func (r *MetricsRepository) RecordTelemetry(ctx context.Context, s telemetry.Sample) error {
	points := make([]metricPoint, len(s.Points))
	for i, pt := range s.Points {
		points[i] = metricPoint{
			clientID: DefaultClientID, kind: telemetry.TargetKind, targetID: s.Interface,
			metric: pt.Type, unit: pt.Unit, at: s.At, value: pt.Value,
		}
	}
	return r.record(ctx, points)
}

// InterfaceErrorPeaks reads the error and discard rates RecordInterfaceRates
// stored for one interface in the window (from, to].
func (r *MetricsRepository) InterfaceErrorPeaks(
	ctx context.Context, clientID, targetID string, ifIndex uint32, from, to time.Time,
) (ifrate.ErrorPeaks, error) {
	rows, err := r.db.Query(ctx, `
		SELECT s.metric_type, MAX(m.value), COUNT(*)
		`+seriesSamples+`
		WHERE s.target_id = ? AND s.metric_type IN (?, ?, ?, ?)
		  AND m.ts > ? AND m.ts <= ?
		  AND s.client_id = ? AND s.target_kind = ?
		GROUP BY s.metric_type
	`, rateKey(targetID, ifIndex),
		ifrate.MetricInErrors, ifrate.MetricOutErrors, ifrate.MetricInDiscards, ifrate.MetricOutDiscards,
		from.Unix(), to.Unix(), clientID, ifrate.TargetKind)
	if err != nil {
		return ifrate.ErrorPeaks{}, fmt.Errorf("query interface error peaks: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var peaks ifrate.ErrorPeaks
	for rows.Next() {
		var metric string
		var peak float64
		var polls int
		if scanErr := rows.Scan(&metric, &peak, &polls); scanErr != nil {
			return ifrate.ErrorPeaks{}, fmt.Errorf("scan interface error peak: %w", scanErr)
		}
		// Every rated poll stores all four, so each count is the poll count.
		peaks.Polls = polls
		switch metric {
		case ifrate.MetricInErrors:
			peaks.InErrors = peak
		case ifrate.MetricOutErrors:
			peaks.OutErrors = peak
		case ifrate.MetricInDiscards:
			peaks.InDiscards = peak
		case ifrate.MetricOutDiscards:
			peaks.OutDiscards = peak
		}
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return ifrate.ErrorPeaks{}, fmt.Errorf("interface error peaks rows: %w", rowsErr)
	}
	return peaks, nil
}

// DeleteOlderThan removes samples older than the given time, and the series
// left with none.
func (r *MetricsRepository) DeleteOlderThan(ctx context.Context, cutoff time.Time) (int64, error) {
	deleted, err := r.db.purgeOlderThan(ctx, "metric_samples", `
		DELETE FROM metric_samples WHERE (series_id, ts) IN (
			SELECT m.series_id, m.ts `+seriesSamples+` AND m.ts < ? LIMIT ?
		)`, cutoff.Unix())
	if err != nil {
		return deleted, err
	}
	if _, err = r.db.Exec(ctx, `
		DELETE FROM metric_series
		WHERE NOT EXISTS (SELECT 1 FROM metric_samples WHERE series_id = metric_series.id)
	`); err != nil {
		return deleted, fmt.Errorf("purge metric_series: %w", err)
	}
	return deleted, r.db.retireOldMetrics(ctx, cutoff)
}

// retireOldMetrics purges the table that metric_samples replaced in schema 50,
// and drops it once it is empty. Nothing reads its rows, but dropping them all
// at once would keep Seed from starting for minutes. While measurements are
// paused for lack of room, all of them go.
func (db *DB) retireOldMetrics(ctx context.Context, cutoff time.Time) error {
	var exists bool
	if err := db.QueryRow(ctx, oldMetricsExist).Scan(&exists); err != nil {
		return fmt.Errorf("look for the old metrics table: %w", err)
	}
	if !exists {
		return nil
	}
	if db.pause.Load() {
		cutoff = time.Now().Add(time.Hour)
	}
	if _, err := db.purgeOlderThan(ctx, "metrics",
		`DELETE FROM metrics WHERE id IN (SELECT id FROM metrics WHERE timestamp < ? LIMIT ?)`,
		cutoff.UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	return dropOldMetricsIfEmpty(ctx, db.writeConn)
}

const oldMetricsExist = `SELECT EXISTS (SELECT 1 FROM sqlite_schema WHERE type = 'table' AND name = 'metrics')`

// dropOldMetricsIfEmpty also runs after the migrations, so that a new database
// starts without the table.
func dropOldMetricsIfEmpty(ctx context.Context, conn *sql.DB) error {
	var found bool
	if err := conn.QueryRowContext(ctx, oldMetricsExist).Scan(&found); err != nil {
		return fmt.Errorf("look for the old metrics table: %w", err)
	}
	if !found {
		return nil
	}
	if err := conn.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM metrics)`).Scan(&found); err != nil {
		return fmt.Errorf("look for old metrics: %w", err)
	}
	if found {
		return nil
	}
	if _, err := conn.ExecContext(ctx, `DROP TABLE IF EXISTS metrics`); err != nil {
		return fmt.Errorf("drop the old metrics table: %w", err)
	}
	return nil
}

// RecordSpeedTest stores a speed test result.
func (r *MetricsRepository) RecordSpeedTest(ctx context.Context, result *SpeedTestResult) error {
	if result.Timestamp.IsZero() {
		result.Timestamp = time.Now().UTC()
	}

	res, err := r.db.Exec(ctx, `
		INSERT INTO speedtest_results
		(interface_name, server_name, server_location, download_mbps, upload_mbps,
		 latency_ms, jitter_ms, packet_loss, timestamp, metadata_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, result.InterfaceName, result.ServerName, result.ServerLocation,
		result.DownloadMbps, result.UploadMbps, result.LatencyMs, result.JitterMs,
		result.PacketLoss, result.Timestamp.Format(time.RFC3339), result.Metadata)
	if err != nil {
		return fmt.Errorf("failed to record speed test: %w", err)
	}

	id, err := res.LastInsertId()
	if err == nil {
		result.ID = id
	}

	return nil
}
