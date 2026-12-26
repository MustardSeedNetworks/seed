package database

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/reporting"
	"github.com/MustardSeedNetworks/seed/internal/security/vulntriage"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/telemetry"
)

// ReportMetricsRepository implements reporting.MetricsRepo over the diagnostics tables. The
// SQL and scanning were lifted verbatim from the reporting package
// (services_aggregator.go) when reporting was made I/O-free — Phase 3 slice
// 1b-v. The repo returns raw results (e.g. severity → count); the domain owns
// the severity-bucket and category semantics.
type ReportMetricsRepository struct {
	db reportReader
}

// NewReportMetricsRepository constructs a ReportMetricsRepository backed by db.
func NewReportMetricsRepository(db *DB) *ReportMetricsRepository {
	return &ReportMetricsRepository{db: reportReader{db}}
}

// Compile-time assertion that the adapter satisfies reporting's port.
var _ reporting.MetricsRepo = (*ReportMetricsRepository)(nil)

// withHeardDevices names the devices heard since its one parameter. A device
// known both with and without its MAC address has two records at one IP address in
// one network; both name the one with the MAC as the device. Records whose network
// is not known count as in one.
const withHeardDevices = `
	WITH with_mac AS (
		SELECT ip_address, network_id, MAX(id) AS id FROM devices
		WHERE last_seen >= ?1 AND COALESCE(mac_address, '') != ''
		GROUP BY ip_address, network_id
	), heard AS (
		SELECT d.id, CASE WHEN COALESCE(d.mac_address, '') = ''
			THEN COALESCE(m.id, d.id) ELSE d.id END AS device
		FROM devices d LEFT JOIN with_mac m
			ON m.ip_address = d.ip_address AND m.network_id IS d.network_id
		WHERE d.last_seen >= ?1
	)`

// CountDevices returns how many devices were heard since `since`.
func (r *ReportMetricsRepository) CountDevices(ctx context.Context, since time.Time) (int, error) {
	var count int
	row := r.db.QueryRow(ctx, withHeardDevices+" SELECT COUNT(DISTINCT device) FROM heard",
		since.UTC().Format(time.RFC3339))
	if err := row.Scan(&count); err != nil {
		return 0, fmt.Errorf("counting devices: %w", err)
	}
	return count, nil
}

// VulnerabilitySeverityCounts returns severity → count of the open findings
// on the devices heard since `since`, whenever they were found; resolved and
// ignored findings are not counted.
func (r *ReportMetricsRepository) VulnerabilitySeverityCounts(
	ctx context.Context,
	since time.Time,
) (map[string]int, error) {
	rows, err := r.db.Query(ctx, withHeardDevices+`
		SELECT COALESCE(severity, ''), COUNT(DISTINCT device || ' ' || cve_id)
		FROM device_vulnerabilities JOIN heard ON heard.id = device_id
		WHERE status NOT IN (?2, ?3)
		GROUP BY severity
	`, since.UTC().Format(time.RFC3339), vulntriage.StatusResolved, vulntriage.StatusIgnored)
	if err != nil {
		return nil, fmt.Errorf("querying vulnerability counts: %w", err)
	}
	defer rows.Close()

	counts := make(map[string]int)
	for rows.Next() {
		var severity string
		var count int
		if scanErr := rows.Scan(&severity, &count); scanErr != nil {
			return nil, fmt.Errorf("scanning vulnerability count: %w", scanErr)
		}
		counts[severity] = count
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("iterating vulnerability counts: %w", rowsErr)
	}

	return counts, nil
}

// PerformanceMetrics returns averaged latency / packet-loss / bandwidth /
// uptime since `since`. Gateway figures come from the telemetry series in
// metric_samples; uptime is the share of gateway samples that got a reply, 100% when
// there are none.
func (r *ReportMetricsRepository) PerformanceMetrics(
	ctx context.Context,
	since time.Time,
) (reporting.PerformanceMetrics, error) {
	var perf reporting.PerformanceMetrics

	var latency, loss, reachable weightedMean
	err := eachMetricHour(ctx, r.db, metricHours{
		kind:    telemetry.TargetKind,
		metrics: []string{telemetry.GatewayLatencyMs, telemetry.GatewayLossPct, telemetry.GatewayReachable},
		from:    since, to: untilNow(),
	}, func(h metricHour) {
		switch h.metric {
		case telemetry.GatewayLatencyMs:
			latency.add(h)
		case telemetry.GatewayLossPct:
			loss.add(h)
		case telemetry.GatewayReachable:
			reachable.add(h)
		}
	})
	if err != nil {
		return perf, fmt.Errorf("querying gateway telemetry: %w", err)
	}
	perf.AvgLatencyMs = latency.value()
	perf.AvgPacketLoss = loss.value()
	perf.UptimePercent = percentScale
	if reachable.samples > 0 {
		perf.UptimePercent = reachable.value() * percentScale
	}

	row := r.db.QueryRow(ctx, `
		SELECT AVG((download_mbps + upload_mbps) / 2)
		FROM speedtest_results
		WHERE timestamp >= ?
	`, since.UTC().Format(time.RFC3339))

	var avgBandwidth sql.NullFloat64
	if err = row.Scan(&avgBandwidth); err != nil {
		return perf, fmt.Errorf("querying speed tests: %w", err)
	}
	perf.AvgBandwidthMbps = avgBandwidth.Float64

	return perf, nil
}

// TopIssues returns the highest-impact open vulnerability issues, and on how many
// of the devices heard since `since` each is.
func (r *ReportMetricsRepository) TopIssues(
	ctx context.Context, since time.Time,
) ([]reporting.IssueSummary, error) {
	rows, err := r.db.Query(ctx, withHeardDevices+`
		SELECT COALESCE(severity, ''), COALESCE(description, cve_id), COUNT(DISTINCT device) AS count
		FROM device_vulnerabilities JOIN heard ON heard.id = device_id
		WHERE status NOT IN (?2, ?3)
		GROUP BY cve_id
		ORDER BY
			CASE severity
				WHEN 'critical' THEN 1
				WHEN 'high' THEN 2
				WHEN 'medium' THEN 3
				ELSE 4
			END,
			count DESC
		LIMIT 10
	`, since.UTC().Format(time.RFC3339), vulntriage.StatusResolved, vulntriage.StatusIgnored)
	if err != nil {
		return nil, fmt.Errorf("querying top issues: %w", err)
	}
	defer rows.Close()

	var issues []reporting.IssueSummary
	for rows.Next() {
		var issue reporting.IssueSummary
		if scanErr := rows.Scan(&issue.Severity, &issue.Description, &issue.Count); scanErr != nil {
			return nil, fmt.Errorf("scanning top issue: %w", scanErr)
		}
		issue.Category = "vulnerability"
		issues = append(issues, issue)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("iterating top issues: %w", rowsErr)
	}

	return issues, nil
}

// untilNow bounds a window that is open at its end. It lies past the present
// second, which may have samples already.
func untilNow() time.Time { return time.Now().Add(time.Minute) }
