package reporting_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/roots/pkg/reporttext"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/reporting"
)

// stepMetrics is a report read that ends as the test says: with the error sent
// on end, or when its context does.
type stepMetrics struct {
	nopMetricsRepo

	started chan struct{}
	end     chan error
	panics  atomic.Bool
}

func (m *stepMetrics) CountDevices(ctx context.Context, _ time.Time) (int, error) {
	if m.panics.Load() {
		panic("forced fault in a report")
	}
	m.started <- struct{}{}
	select {
	case err := <-m.end:
		return 1, err
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

// scheduled is a scheduler over a real store, with the alerts it raises.
type scheduled struct {
	*reporting.SchedulerService

	db      *database.DB
	repo    *database.ReportScheduleRepository
	reports *reporting.GeneratorService
	metrics *stepMetrics
	runs    sync.WaitGroup
}

func newScheduled(t *testing.T, opts ...reporting.GeneratorOption) *scheduled {
	t.Helper()
	s := &scheduled{
		db:      dbtest.Open(t),
		metrics: &stepMetrics{started: make(chan struct{}, 4), end: make(chan error)},
	}
	s.repo = database.NewReportScheduleRepository(s.db)
	cfg := testConfig()
	templates := reporting.NewTemplateService(cfg)
	require.NoError(t, templates.Load())
	s.reports = reporting.NewGeneratorService(cfg, database.NewReportRepository(s.db), templates,
		reporting.NewAggregatorService(cfg, s.metrics), opts...)
	s.reports.SetReportsPath(t.TempDir())
	s.start(t)
	return s
}

// start is Seed starting on the store as it stands.
func (s *scheduled) start(t *testing.T) {
	t.Helper()
	require.NoError(t, s.reports.Load(t.Context()))
	s.SchedulerService = reporting.NewSchedulerService(testConfig(), s.repo, s.reports)
	s.SetAlertWriter(func() reporting.AlertWriter { return s.db.Alerts() })
	require.NoError(t, s.Load(t.Context()))
}

func (s *scheduled) create(t *testing.T, name string) string {
	t.Helper()
	sr := &reporting.ScheduledReport{
		Name: name, Template: "executive", Format: reporting.FormatHTML, Enabled: true,
		Schedule:   reporting.Schedule{Frequency: reporting.FrequencyDaily, Hour: 6, Timezone: "UTC"},
		Parameters: reporting.ReportParams{Language: reporttext.English},
	}
	require.NoError(t, s.Create(t.Context(), sr))
	return sr.ID
}

func (s *scheduled) get(t *testing.T, id string) *reporting.ScheduledReport {
	t.Helper()
	sr, err := s.Get(t.Context(), id)
	require.NoError(t, err)
	return sr
}

// run starts a run and returns once its report is being read.
func (s *scheduled) run(t *testing.T, id string) {
	t.Helper()
	sr := s.get(t, id)
	s.runs.Go(func() { s.ExportRunScheduledReport(t.Context(), sr) })
	<-s.metrics.started
	require.Eventually(t, func() bool {
		o := s.get(t, id).Outcome
		return o != nil && o.Result == reporting.RunRunning
	}, 10*time.Second, time.Millisecond)
}

// finish lets the report being read end with err, and waits for the run.
func (s *scheduled) finish(err error) {
	s.metrics.end <- err
	s.runs.Wait()
}

func (s *scheduled) openAlerts(t *testing.T) []*alerts.Alert {
	t.Helper()
	open, err := s.db.Alerts().List(t.Context(), alerts.ListOptions{UnresolvedOnly: true})
	require.NoError(t, err)
	return open
}

var errRead = errors.New("no such table")

// A report that fails after it was queued is a failed run, told by one alert
// until a run works.
func TestAFailedScheduledReportIsToldOnceAndUntilOneWorks(t *testing.T) {
	s := newScheduled(t)
	id := s.create(t, "Nightly")

	for range 2 {
		s.run(t, id)
		s.finish(errRead)
		failed := s.get(t, id)
		require.NotNil(t, failed.LastRun)
		assert.Equal(t, reporting.RunFailed, failed.Outcome.Result)
		assert.Equal(t, reporting.ReasonOther, failed.Outcome.Reason)
		open := s.openAlerts(t)
		require.Len(t, open, 1)
		assert.Equal(t, alerts.RuleReportScheduleFailed, open[0].Rule)
		assert.Equal(t, `Scheduled report "Nightly" failed`, open[0].Title)
		assert.JSONEq(t, fmt.Sprintf(`{"scheduleId":%q,"name":"Nightly"}`, id), open[0].Metadata)
	}

	edit := *s.get(t, id)
	edit.Name = "Nightly report"
	require.NoError(t, s.Update(t.Context(), &edit))
	assert.Equal(t, reporting.RunFailed, s.get(t, id).Outcome.Result, "an edit proves nothing")
	assert.Len(t, s.openAlerts(t), 1)

	s.start(t)
	assert.Equal(t, reporting.RunFailed, s.get(t, id).Outcome.Result, "after a restart")

	s.run(t, id)
	s.finish(nil)
	assert.Equal(t, reporting.RunWorked, s.get(t, id).Outcome.Result)
	assert.Empty(t, s.openAlerts(t))
}

// A schedule that is deleted or switched off needs nobody's attention: its alert
// resolves, and the end of a run it no longer waits for changes nothing.
func TestADroppedScheduleHasNoAlert(t *testing.T) {
	drops := map[string]func(*testing.T, *scheduled, string){
		"deleted": func(t *testing.T, s *scheduled, id string) {
			t.Helper()
			require.NoError(t, s.Delete(t.Context(), id))
		},
		"switched off": func(t *testing.T, s *scheduled, id string) {
			t.Helper()
			off := *s.get(t, id)
			off.Enabled = false
			require.NoError(t, s.Update(t.Context(), &off))
		},
	}
	for name, drop := range drops {
		t.Run(name+" after a failure", func(t *testing.T) {
			s := newScheduled(t)
			id := s.create(t, "Nightly")
			s.run(t, id)
			s.finish(errRead)
			require.Len(t, s.openAlerts(t), 1)
			drop(t, s, id)
			assert.Empty(t, s.openAlerts(t))
		})
		for how, end := range map[string]error{"works": nil, "fails": errRead} {
			t.Run(name+" before the run "+how, func(t *testing.T) {
				s := newScheduled(t)
				id := s.create(t, "Nightly")
				s.run(t, id)
				drop(t, s, id)
				s.finish(end)
				assert.Empty(t, s.openAlerts(t))
				rows, err := s.repo.ListSchedules(t.Context())
				require.NoError(t, err)
				for _, row := range rows {
					assert.Nil(t, row.Outcome)
					assert.False(t, row.Enabled)
				}
			})
		}
	}
}

// Seed stopping in the middle of a report fails the run at the next start.
func TestARunSeedStoppedInIsInterrupted(t *testing.T) {
	s := newScheduled(t)
	id := s.create(t, "Nightly")
	due := s.get(t, id).NextRun
	ctx, stop := context.WithCancel(t.Context())
	sr := s.get(t, id)
	s.runs.Go(func() { s.ExportRunScheduledReport(ctx, sr) })
	<-s.metrics.started
	require.Eventually(t, func() bool { return s.get(t, id).Outcome != nil }, 10*time.Second, time.Millisecond)
	stop()
	s.runs.Wait() // does not wait for the report, which is still being read

	for range 2 {
		s.start(t)
		s.ExportCheckSchedules(t.Context())
		o := s.get(t, id).Outcome
		assert.Equal(t, reporting.RunFailed, o.Result)
		assert.Equal(t, reporting.ReasonInterrupted, o.Reason)
		assert.WithinDuration(t, *due, *o.Due, time.Second)
		assert.Len(t, s.openAlerts(t), 1)
	}
	s.metrics.end <- nil
}

// Seed can stop after a report ended and before its schedule noted that. The next
// start goes by the report.
func TestARunWhoseReportEndedIsNotInterrupted(t *testing.T) {
	for name, tc := range map[string]struct {
		end    error
		result reporting.RunResult
		reason reporting.RunReason
		alerts int
	}{
		"completed": {nil, reporting.RunWorked, "", 0},
		"failed":    {errRead, reporting.RunFailed, reporting.ReasonOther, 1},
	} {
		t.Run(name, func(t *testing.T) {
			s := newScheduled(t)
			id := s.create(t, "Nightly")
			ctx, stop := context.WithCancel(t.Context())
			sr := s.get(t, id)
			s.runs.Go(func() { s.ExportRunScheduledReport(ctx, sr) })
			<-s.metrics.started
			require.Eventually(t, func() bool { return s.get(t, id).Outcome != nil },
				10*time.Second, time.Millisecond)
			stop()
			s.runs.Wait()
			s.metrics.end <- tc.end
			require.Eventually(t, func() bool {
				reports, err := s.reports.ListReports(t.Context())
				return err == nil && len(reports) == 1 &&
					(reports[0].Status == reporting.StatusComplete || reports[0].Status == reporting.StatusFailed)
			}, 10*time.Second, time.Millisecond)

			s.start(t)
			s.ExportCheckSchedules(t.Context())
			o := s.get(t, id).Outcome
			assert.Equal(t, tc.result, o.Result)
			assert.Equal(t, tc.reason, o.Reason)
			assert.Len(t, s.openAlerts(t), tc.alerts)
		})
	}
}

// unsavedReports loses the end of every report, as a store that fails does.
type unsavedReports struct{ *database.ReportRepository }

func (r unsavedReports) UpdateReport(ctx context.Context, report *reporting.Report) (bool, error) {
	if report.Status == reporting.StatusComplete {
		return false, errRead
	}
	return r.ReportRepository.UpdateReport(ctx, report)
}

// A report whose end cannot be saved is not in the list as finished. That is a
// failed run, not a report somebody deleted.
func TestAReportThatCannotBeSavedIsAFailedRun(t *testing.T) {
	s := newScheduled(t)
	cfg := testConfig()
	templates := reporting.NewTemplateService(cfg)
	require.NoError(t, templates.Load())
	s.reports = reporting.NewGeneratorService(cfg, unsavedReports{database.NewReportRepository(s.db)}, templates,
		reporting.NewAggregatorService(cfg, s.metrics))
	s.reports.SetReportsPath(t.TempDir())
	s.start(t)
	id := s.create(t, "Nightly")
	s.run(t, id)
	s.finish(nil)
	o := s.get(t, id).Outcome
	require.NotNil(t, o)
	assert.Equal(t, reporting.RunFailed, o.Result)
	assert.Equal(t, reporting.ReasonOther, o.Reason)
	assert.Len(t, s.openAlerts(t), 1)
}

// A panic while a report is made fails that report. Seed goes on, and the next
// report gets its turn.
func TestAPanicInAReportFailsThatReport(t *testing.T) {
	s := newScheduled(t)
	id := s.create(t, "Nightly")
	s.metrics.panics.Store(true)
	s.ExportRunScheduledReport(t.Context(), s.get(t, id))

	o := s.get(t, id).Outcome
	assert.Equal(t, reporting.RunFailed, o.Result)
	assert.Equal(t, reporting.ReasonOther, o.Reason)
	assert.Len(t, s.openAlerts(t), 1)
	failed, err := s.reports.GetReport(t.Context(), o.ReportID)
	require.NoError(t, err)
	assert.Equal(t, reporting.StatusFailed, failed.Status)
	assert.NotContains(t, failed.Error, "forced fault")

	s.metrics.panics.Store(false)
	s.run(t, id)
	s.finish(nil)
	assert.Equal(t, reporting.RunWorked, s.get(t, id).Outcome.Result)
	assert.Empty(t, s.openAlerts(t))
}

// A report that hangs does not hold up the scheduler: the next schedule runs on
// time, and its report follows when the first one's time is up.
func TestAHangingReportHoldsUpNothing(t *testing.T) {
	s := newScheduled(t, reporting.WithReportTimeLimit(2*time.Second))
	hanging, next := s.create(t, "Hanging"), s.create(t, "Next")
	past := time.Now().Add(-2 * time.Hour)
	makeDue := func(id string) {
		sr := s.get(t, id)
		sr.NextRun = &past
		require.NoError(t, s.repo.SaveSchedule(t.Context(), sr))
	}
	result := func(id string) reporting.RunResult {
		if o := s.get(t, id).Outcome; o != nil {
			return o.Result
		}
		return ""
	}
	soon := func(what string, ok func() bool) {
		require.Eventually(t, ok, 10*time.Second, time.Millisecond, what)
	}

	makeDue(hanging)
	s.start(t)
	s.ExportCheckSchedules(t.Context())
	<-s.metrics.started
	soon("the first runs", func() bool { return result(hanging) == reporting.RunRunning })
	assert.WithinDuration(t, past, *s.get(t, hanging).Outcome.Due, time.Second, "a late run says when it was due")

	makeDue(next)
	require.NoError(t, s.ExportLoadSchedules(t.Context()))
	s.ExportCheckSchedules(t.Context())
	soon("the second runs too", func() bool { return result(next) == reporting.RunRunning })

	<-s.metrics.started // the first one's time was up
	s.metrics.end <- nil
	soon("the second works", func() bool { return result(next) == reporting.RunWorked })
}

// Seed stops without waiting for a report that hangs.
func TestTheSchedulerStopsWhileAReportHangs(t *testing.T) {
	s := newScheduled(t)
	sr := s.get(t, s.create(t, "Hanging"))
	past := time.Now().Add(-time.Minute)
	sr.NextRun = &past
	require.NoError(t, s.repo.SaveSchedule(t.Context(), sr))
	scheduler := reporting.NewSchedulerService(testConfig(), s.repo, s.reports,
		reporting.WithTickInterval(time.Millisecond))
	require.NoError(t, scheduler.Load(t.Context()))

	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	go func() { ended <- scheduler.Run(ctx) }()
	<-s.metrics.started
	stop()
	select {
	case err := <-ended:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("the scheduler waits for the report")
	}
	s.metrics.end <- nil
}

func TestAFailedRunHasAReason(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		cause  error
		reason reporting.RunReason
		path   string
	}{
		"not writable": {&fs.PathError{Op: "open", Path: "/var/reports", Err: fs.ErrPermission}, reporting.ReasonNotWritable, "/var/reports"},
		"language":     {reporttext.ErrLanguage, reporting.ReasonNoLanguage, ""},
		"no path":      {fs.ErrPermission, reporting.ReasonOther, ""},
		"unknown":      {errRead, reporting.ReasonOther, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			o := reporting.ExportFailedRun(fmt.Errorf("saving report file: %w", tc.cause))
			assert.Equal(t, reporting.RunFailed, o.Result)
			assert.Equal(t, tc.reason, o.Reason)
			assert.Equal(t, tc.path, o.Path)
		})
	}
}

func TestAReportStoppedByItsTimeLimitSaysHowLongItHad(t *testing.T) {
	s := newScheduled(t, reporting.WithReportTimeLimit(30*time.Millisecond))
	id := s.create(t, "Nightly")
	s.ExportRunScheduledReport(t.Context(), s.get(t, id))
	o := s.get(t, id).Outcome
	assert.Equal(t, reporting.ReasonTookTooLong, o.Reason)
	assert.InDelta(t, 0.0005, o.Minutes, 1e-9)
}

// The store itself refuses the end of a run it does not wait for.
func TestFinishRunChecksTheRow(t *testing.T) {
	db := dbtest.Open(t)
	repo := database.NewReportScheduleRepository(db)
	sr := &reporting.ScheduledReport{
		ID: "s1", Name: "Nightly", Template: "executive", Format: reporting.FormatJSON, Enabled: true,
		Outcome: &reporting.RunOutcome{Result: reporting.RunRunning, ReportID: "r1"},
	}
	finish := func(reportID string) bool {
		ended := *sr
		ended.Outcome = &reporting.RunOutcome{Result: reporting.RunFailed, Reason: reporting.ReasonOther}
		stored, err := repo.FinishRun(t.Context(), &ended, reportID)
		require.NoError(t, err)
		return stored
	}
	assert.False(t, finish("r1"), "no row")
	require.NoError(t, repo.SaveSchedule(t.Context(), sr))
	assert.False(t, finish("r0"), "an earlier run")
	sr.Enabled = false
	require.NoError(t, repo.SaveSchedule(t.Context(), sr))
	assert.False(t, finish("r1"), "switched off")
	sr.Enabled = true
	require.NoError(t, repo.SaveSchedule(t.Context(), sr))
	assert.True(t, finish("r1"))
	assert.False(t, finish("r1"), "ended already")
}
