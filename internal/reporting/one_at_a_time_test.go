package reporting_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/roots/pkg/reporttext"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/reporting"
)

// blockingMetrics is a report read that lasts until it is released or its
// context ends.
type blockingMetrics struct {
	nopMetricsRepo

	started chan struct{}
	release chan struct{}
}

func newBlockingMetrics() *blockingMetrics {
	return &blockingMetrics{started: make(chan struct{}, 2), release: make(chan struct{})}
}

func (m *blockingMetrics) CountDevices(ctx context.Context, _ time.Time) (int, error) {
	m.started <- struct{}{}
	select {
	case <-m.release:
		return 1, nil
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

func newReportStore(t *testing.T) *finishedReports {
	t.Helper()
	return &finishedReports{
		ReportRepo: database.NewReportRepository(dbtest.Open(t)),
		finished:   make(chan string, 2),
	}
}

func newMetricsGenerator(
	t *testing.T, reports reporting.ReportRepo, metrics reporting.MetricsRepo, opts ...reporting.GeneratorOption,
) *reporting.GeneratorService {
	t.Helper()
	cfg := testConfig()
	gen := reporting.NewGeneratorService(cfg, reports, reporting.NewTemplateService(cfg),
		reporting.NewAggregatorService(cfg, metrics), opts...)
	gen.SetReportsPath(t.TempDir())
	return gen
}

func generateJSON(t *testing.T, gen *reporting.GeneratorService) string {
	t.Helper()
	report, err := gen.Generate(
		t.Context(),
		reporting.ReportTypeExecutive,
		reporting.FormatJSON,
		&reporting.ReportParams{Language: reporttext.English},
	)
	require.NoError(t, err)
	return report.ID
}

func reportOf(t *testing.T, gen *reporting.GeneratorService, id string) *reporting.Report {
	t.Helper()
	report, err := gen.GetReport(t.Context(), id)
	require.NoError(t, err)
	return report
}

// TestReportsAreGeneratedOneAtATime pins seed#4410: a second report waits as
// pending while the first one reads, then runs.
func TestReportsAreGeneratedOneAtATime(t *testing.T) {
	metrics := newBlockingMetrics()
	reports := newReportStore(t)
	gen := newMetricsGenerator(t, reports, metrics)

	first := generateJSON(t, gen)
	<-metrics.started
	second := generateJSON(t, gen)

	select {
	case <-metrics.started:
		t.Fatal("a second report started while the first was being generated")
	case <-time.After(50 * time.Millisecond):
	}
	assert.Equal(t, reporting.StatusGenerating, reportOf(t, gen, first).Status)
	assert.Equal(t, reporting.StatusPending, reportOf(t, gen, second).Status)

	close(metrics.release)
	assert.Equal(t, first, <-reports.finished)
	assert.Equal(t, second, <-reports.finished)
	assert.Equal(t, reporting.StatusComplete, reportOf(t, gen, second).Status)
}

// TestAReportThatTakesTooLongFailsAndFreesItsPlace: the operator reads that it
// took too long, and the next report still runs.
func TestAReportThatTakesTooLongFailsAndFreesItsPlace(t *testing.T) {
	metrics := newBlockingMetrics()
	reports := newReportStore(t)
	gen := newMetricsGenerator(t, reports, metrics, reporting.WithReportTimeLimit(20*time.Millisecond))

	for range 2 {
		id := generateJSON(t, gen)
		require.Equal(t, id, <-reports.finished)
		report := reportOf(t, gen, id)
		assert.Equal(t, reporting.StatusFailed, report.Status)
		assert.Contains(t, report.Error, "it took too long and was stopped after 20ms")
	}
}

type failingPerformance struct{ nopMetricsRepo }

func (failingPerformance) PerformanceMetrics(
	context.Context, time.Time,
) (reporting.PerformanceMetrics, error) {
	return reporting.PerformanceMetrics{}, errors.New("disk I/O error")
}

// TestAFailedReadFailsTheReport: a section that could not be read is not
// delivered as one with nothing in it.
func TestAFailedReadFailsTheReport(t *testing.T) {
	reports := newReportStore(t)
	gen := newMetricsGenerator(t, reports, failingPerformance{})
	id := generateJSON(t, gen)
	require.Equal(t, id, <-reports.finished)
	assert.Equal(t, reporting.StatusFailed, reportOf(t, gen, id).Status)
}

// TestLoadFailsReportsTheLastRunLeftUnfinished: nothing resumes them.
func TestLoadFailsReportsTheLastRunLeftUnfinished(t *testing.T) {
	reports := newReportStore(t)
	gen := newMetricsGenerator(t, reports, nopMetricsRepo{})
	left := []reporting.ReportStatus{
		reporting.StatusPending, reporting.StatusGenerating, reporting.StatusComplete,
	}
	for _, status := range left {
		require.NoError(t, reports.SaveReport(t.Context(), &reporting.Report{
			Parameters: reporting.ReportParams{Language: reporttext.English},
			ID:         string(status), Name: "r", Type: reporting.ReportTypeExecutive,
			Format: reporting.FormatJSON, Status: status, CreatedAt: time.Now(),
		}))
	}

	require.NoError(t, gen.Load(t.Context()))

	for _, status := range left[:2] {
		report := reportOf(t, gen, string(status))
		assert.Equal(t, reporting.StatusFailed, report.Status, status)
		assert.Contains(t, report.Error, "Seed stopped before the report was finished")
	}
	assert.Equal(t, reporting.StatusComplete, reportOf(t, gen, string(reporting.StatusComplete)).Status)
}
