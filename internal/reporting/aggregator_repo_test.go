package reporting_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/reporting"
)

// fakeMetricsRepo is an in-memory reporting.MetricsRepo. It lets the aggregator's
// severity-bucket and category mapping be tested with no database — the payoff
// of the MetricsRepo port.
type fakeMetricsRepo struct {
	devices   int
	vulns     map[string]int
	perf      reporting.PerformanceMetrics
	topIssues []reporting.IssueSummary

	interfaces []reporting.InterfaceHealth
	alerts     map[string]int
	openAlerts int
	topology   reporting.TopologyChanges
	probes     []reporting.ProbeOutcome
	history    []reporting.InterfaceUtilization
}

func (f *fakeMetricsRepo) CountDevices(context.Context, time.Time) (int, error) {
	return f.devices, nil
}

func (f *fakeMetricsRepo) VulnerabilitySeverityCounts(
	context.Context, time.Time,
) (map[string]int, error) {
	return f.vulns, nil
}

func (f *fakeMetricsRepo) PerformanceMetrics(
	context.Context, time.Time,
) (reporting.PerformanceMetrics, error) {
	return f.perf, nil
}

func (f *fakeMetricsRepo) TopIssues(context.Context, time.Time) ([]reporting.IssueSummary, error) {
	return f.topIssues, nil
}

func (f *fakeMetricsRepo) InterfaceHealth(
	context.Context, reporting.DateRange, *reporting.GroupScope,
) ([]reporting.InterfaceHealth, error) {
	return f.interfaces, nil
}

func (f *fakeMetricsRepo) AlertSeverityCounts(
	context.Context, reporting.DateRange, *reporting.GroupScope,
) (map[string]int, int, error) {
	return f.alerts, f.openAlerts, nil
}

func (f *fakeMetricsRepo) TopologyChanges(
	context.Context, reporting.DateRange, *reporting.GroupScope,
) (reporting.TopologyChanges, error) {
	return f.topology, nil
}

func (f *fakeMetricsRepo) ProbeOutcomes(
	context.Context, reporting.DateRange, *reporting.GroupScope,
) ([]reporting.ProbeOutcome, error) {
	return f.probes, nil
}

func (f *fakeMetricsRepo) InterfaceUtilizationHistory(
	context.Context, reporting.DateRange,
) ([]reporting.InterfaceUtilization, error) {
	return f.history, nil
}

// TestAggregatorService_Aggregate_NoDB verifies the domain maps raw severity
// counts onto VulnCounts — known severities bucket; every severity (including
// unknown ones) still contributes to Total — without touching a database.
func TestAggregatorService_Aggregate_NoDB(t *testing.T) {
	metrics := &fakeMetricsRepo{
		devices: 12,
		vulns:   map[string]int{"critical": 2, "high": 3, "medium": 5, "low": 1, "unknown": 4},
		perf:    reporting.PerformanceMetrics{AvgLatencyMs: 10, UptimePercent: 99.5},
		topIssues: []reporting.IssueSummary{
			{Category: "vulnerability", Description: "CVE-X", Severity: "critical", Count: 2},
		},
	}
	as := reporting.NewAggregatorService(testConfig(), metrics)

	data, err := as.Aggregate(context.Background(), reporting.PeriodWeekly, "", "")
	require.NoError(t, err)

	assert.Equal(t, 12, data.DeviceCount)
	assert.Equal(t, 2, data.VulnCount.Critical)
	assert.Equal(t, 3, data.VulnCount.High)
	assert.Equal(t, 5, data.VulnCount.Medium)
	assert.Equal(t, 1, data.VulnCount.Low)
	assert.Equal(t, 15, data.VulnCount.Total) // 2+3+5+1+4 — unknown counts toward total
	assert.InEpsilon(t, 99.5, data.Performance.UptimePercent, 0.0001)
	assert.Len(t, data.TopIssues, 1)
}
