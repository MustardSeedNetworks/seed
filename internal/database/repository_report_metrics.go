package database

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/reporting"
	"github.com/MustardSeedNetworks/seed/internal/security/vulntriage"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/telemetry"
)

// sqliteDateFormat is the strftime grouping format for trend buckets. It is a
// SQLite-dialect concern, so it lives with the SQL in the adapter.
const sqliteDateFormat = "%Y-%m-%d"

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
// known both with and without its MAC address has two records at one IP address;
// both name the one with the MAC as the device.
const withHeardDevices = `
	WITH with_mac AS (
		SELECT ip_address, MAX(id) AS id FROM devices
		WHERE last_seen >= ?1 AND COALESCE(mac_address, '') != ''
		GROUP BY ip_address
	), heard AS (
		SELECT d.id, CASE WHEN COALESCE(d.mac_address, '') = ''
			THEN COALESCE(m.id, d.id) ELSE d.id END AS device
		FROM devices d LEFT JOIN with_mac m ON m.ip_address = d.ip_address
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

// Trends returns time-series points for a metric over a period.
func (r *ReportMetricsRepository) Trends(
	ctx context.Context,
	metric, period string,
) ([]reporting.DataPoint, error) {
	// Determine time range and grouping
	now := time.Now()
	var startDate time.Time
	groupFormat, bucketLayout := sqliteDateFormat, time.DateOnly

	switch period {
	case reporting.PeriodDaily:
		startDate = now.AddDate(0, 0, -1)
		groupFormat, bucketLayout = "%Y-%m-%d %H:00", "2006-01-02 15:04"
	case reporting.PeriodMonthly:
		startDate = now.AddDate(0, -1, 0)
	default:
		startDate = now.AddDate(0, 0, -7)
	}

	var query string
	switch metric {
	case "latency":
		return r.latencyTrend(ctx, startDate, period == reporting.PeriodDaily)
	case "bandwidth":
		query = fmt.Sprintf(`
			SELECT strftime('%s', timestamp) as period, AVG(download_mbps)
			FROM speedtest_results
			WHERE timestamp >= ?
			GROUP BY period
			ORDER BY period
		`, groupFormat)
	case "devices":
		query = fmt.Sprintf(`
			SELECT strftime('%s', last_seen) as period, COUNT(*)
			FROM devices
			WHERE last_seen >= ?
			GROUP BY period
			ORDER BY period
		`, groupFormat)
	default:
		return nil, fmt.Errorf("unsupported metric: %s", metric)
	}

	rows, err := r.db.Query(ctx, query, startDate.UTC().Format(time.RFC3339))
	if err != nil {
		return nil, fmt.Errorf("querying trends: %w", err)
	}
	defer rows.Close()

	var points []reporting.DataPoint
	for rows.Next() {
		var periodStr string
		var value float64
		if scanErr := rows.Scan(&periodStr, &value); scanErr != nil {
			continue
		}

		t, _ := time.Parse(bucketLayout, periodStr)
		points = append(points, reporting.DataPoint{
			Timestamp: t,
			Value:     value,
		})
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("iterating trend data: %w", rowsErr)
	}

	return points, nil
}

// untilNow bounds a window that is open at its end. It lies past the present
// second, which may have samples already.
func untilNow() time.Time { return time.Now().Add(time.Minute) }

// latencyTrend is the mean gateway latency by hour, or by day.
func (r *ReportMetricsRepository) latencyTrend(
	ctx context.Context, since time.Time, hourly bool,
) ([]reporting.DataPoint, error) {
	width := hoursPerDay * time.Hour
	if hourly {
		width = time.Hour
	}
	means := make(map[time.Time]*weightedMean)
	err := eachMetricHour(ctx, r.db, metricHours{
		kind: telemetry.TargetKind, metrics: []string{telemetry.GatewayLatencyMs}, from: since, to: untilNow(),
	}, func(h metricHour) {
		bucket := h.start.Truncate(width)
		if means[bucket] == nil {
			means[bucket] = &weightedMean{}
		}
		means[bucket].add(h)
	})
	if err != nil {
		return nil, fmt.Errorf("querying trends: %w", err)
	}
	var points []reporting.DataPoint
	for _, bucket := range slices.SortedFunc(maps.Keys(means), time.Time.Compare) {
		points = append(points, reporting.DataPoint{Timestamp: bucket, Value: means[bucket].value()})
	}
	return points, nil
}
