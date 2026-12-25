package reporting

import (
	"context"
	"time"
)

// ports.go declares the infrastructure interfaces the reporting package
// depends on. The package is persistence-free: it owns these ports, and the
// concrete I/O lives in internal/database (inward-only — the database
// imports reporting, never the reverse).

// ReportRepo persists report records. The SQLite implementation lives in
// internal/database. The service depends on this interface so report
// orchestration can be unit-tested with a fake repo (no database).
type ReportRepo interface {
	// GetReport returns the report row with the given id.
	GetReport(ctx context.Context, id string) (*Report, error)
	// ListReports returns all report rows, newest first.
	ListReports(ctx context.Context) ([]Report, error)
	// SaveReport upserts a report row.
	SaveReport(ctx context.Context, r *Report) error
	// UpdateReport updates an existing report row and reports whether one was
	// matched. Generation runs asynchronously and writes status several times
	// after Generate has returned, so those writes must not recreate a report
	// the caller deleted in the meantime.
	UpdateReport(ctx context.Context, r *Report) (bool, error)
	// FailUnfinished marks every report that is waiting or being generated as
	// failed with reason, and returns how many there were.
	FailUnfinished(ctx context.Context, reason string) (int64, error)
	// DeleteReport removes the report row only; file cleanup is the service's
	// orchestration concern.
	DeleteReport(ctx context.Context, id string) error
}

// ScheduleRepo persists scheduled-report records. The scheduler keeps its
// in-memory map and tick loop; only the row CRUD crosses this port.
type ScheduleRepo interface {
	// ListSchedules returns every persisted scheduled report.
	ListSchedules(ctx context.Context) ([]ScheduledReport, error)
	// SaveSchedule upserts a scheduled-report row.
	SaveSchedule(ctx context.Context, sr *ScheduledReport) error
	// DeleteSchedule removes a scheduled-report row.
	DeleteSchedule(ctx context.Context, id string) error
}

// MetricsRepo reads the aggregate metrics that feed reports. It returns raw
// query results; the domain (AggregatorService) owns the severity-bucket and
// category semantics so the meaning of "critical" stays in the module.
type MetricsRepo interface {
	// CountDevices returns how many devices were heard since the given time.
	CountDevices(ctx context.Context, since time.Time) (int, error)
	// VulnerabilitySeverityCounts returns severity → count of the open findings on
	// the devices heard since the given time. The domain maps these onto VulnCounts.
	VulnerabilitySeverityCounts(ctx context.Context, since time.Time) (map[string]int, error)
	// PerformanceMetrics returns averaged latency / packet-loss / bandwidth /
	// uptime since the given time.
	PerformanceMetrics(ctx context.Context, since time.Time) (PerformanceMetrics, error)
	// TopIssues returns the highest-impact open vulnerability issues, and on how
	// many of the devices heard since the given time each is.
	TopIssues(ctx context.Context, since time.Time) ([]IssueSummary, error)
	// Trends returns time-series points for a metric over a period.
	Trends(ctx context.Context, metric, period string) ([]DataPoint, error)

	// The network summary reads. Each counts only what happened in
	// [window.Start, window.End), and only what group's members did when group
	// is not nil.

	// InterfaceHealth returns one row per interface that was rated in the
	// window, with its utilization and error and discard rates.
	InterfaceHealth(ctx context.Context, window DateRange, group *GroupScope) ([]InterfaceHealth, error)
	// AlertSeverityCounts returns severity → count of the alerts raised in the
	// window, and how many of those are still unresolved.
	AlertSeverityCounts(
		ctx context.Context,
		window DateRange,
		group *GroupScope,
	) (counts map[string]int, open int, err error)
	// TopologyChanges returns the nodes and links first seen in the window.
	TopologyChanges(ctx context.Context, window DateRange, group *GroupScope) (TopologyChanges, error)
	// ProbeOutcomes returns one row per probe that ran in the window.
	ProbeOutcomes(ctx context.Context, window DateRange, group *GroupScope) ([]ProbeOutcome, error)

	// InterfaceUtilizationHistory returns one entry per interface rated in
	// [window.Start, window.End), with its hourly utilization in time order.
	InterfaceUtilizationHistory(ctx context.Context, window DateRange) ([]InterfaceUtilization, error)
}

// ExportRepo reads raw rows for bulk data export. Rows are returned as generic
// maps because the export serializers (JSON/CSV) are schema-agnostic.
type ExportRepo interface {
	// ExportDevices returns all device rows, newest-seen first.
	ExportDevices(ctx context.Context) ([]map[string]any, error)
	// ExportVulnerabilities returns all vulnerability rows joined to device IPs.
	ExportVulnerabilities(ctx context.Context) ([]map[string]any, error)
}
