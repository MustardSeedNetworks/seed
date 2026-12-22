package database

// repository_scrape.go holds the two reads only the Prometheus export needs:
// each probe's latest result, and the open alert counts. Every other source
// of GET /api/v1/metrics is an existing use-case.

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/timeseries/scrape"
)

// ProbeStatuses lists clientID's enabled probes, each with its newest result.
// A probe that has never run has a zero LastRun.
func (r *ProbeRepository) ProbeStatuses(ctx context.Context, clientID string) ([]scrape.ProbeStatus, error) {
	rows, err := r.db.Query(ctx, `
		SELECT p.id, p.kind, p.display_name, pr.timestamp, pr.success, pr.latency_ms, pr.error
		FROM probes p
		LEFT JOIN probe_results pr ON pr.id = (
			SELECT id FROM probe_results
			WHERE probe_id = p.id AND client_id = p.client_id
			ORDER BY timestamp DESC, id DESC
			LIMIT 1
		)
		WHERE p.client_id = ? AND p.enabled = 1
		ORDER BY p.id
	`, clientID)
	if err != nil {
		return nil, fmt.Errorf("query probe statuses: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []scrape.ProbeStatus
	for rows.Next() {
		var (
			s       scrape.ProbeStatus
			ts      sql.NullString
			success sql.NullInt64
			latency sql.NullFloat64
			errText sql.NullString
		)
		scanErr := rows.Scan(&s.ProbeID, &s.Kind, &s.Name, &ts, &success, &latency, &errText)
		if scanErr != nil {
			return nil, fmt.Errorf("scan probe status: %w", scanErr)
		}
		if ts.Valid {
			s.LastRun, err = time.Parse(time.RFC3339Nano, ts.String)
			if err != nil {
				return nil, fmt.Errorf("probe %s result timestamp: %w", s.ProbeID, err)
			}
			s.Success = success.Int64 == 1
			s.LatencyMs = latency.Float64
			s.Error = errText.String
		}
		out = append(out, s)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("iterate probe statuses: %w", rowsErr)
	}
	return out, nil
}

// OpenAlertCounts counts unresolved alerts by severity and acknowledgement.
func (r *AlertRepository) OpenAlertCounts(ctx context.Context) ([]scrape.AlertCount, error) {
	rows, err := r.db.Query(ctx, `
		SELECT severity, acknowledged, COUNT(*)
		FROM alerts
		WHERE resolved = 0
		GROUP BY severity, acknowledged
	`)
	if err != nil {
		return nil, fmt.Errorf("count open alerts: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []scrape.AlertCount
	for rows.Next() {
		var (
			c     scrape.AlertCount
			acked int64
		)
		if scanErr := rows.Scan(&c.Severity, &acked, &c.N); scanErr != nil {
			return nil, fmt.Errorf("scan open alert count: %w", scanErr)
		}
		c.Acknowledged = acked == 1
		out = append(out, c)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("iterate open alert counts: %w", rowsErr)
	}
	return out, nil
}
