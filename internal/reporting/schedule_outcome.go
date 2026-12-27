package reporting

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr/classify"
	"github.com/MustardSeedNetworks/roots/pkg/reporttext"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// RunResult is how a scheduled run went.
type RunResult string

// Run results.
const (
	RunRunning RunResult = "running"
	RunWorked  RunResult = "worked"
	RunFailed  RunResult = "failed"
)

// RunReason is why a scheduled run failed, as a code: the page words it in the
// reader's language.
type RunReason string

// Run reasons.
const (
	ReasonNoLanguage       RunReason = "noLanguage"
	ReasonGroupUnavailable RunReason = "groupUnavailable"
	ReasonTookTooLong      RunReason = "tookTooLong"
	ReasonDiskFull         RunReason = "diskFull"
	ReasonNotWritable      RunReason = "notWritable"
	ReasonInterrupted      RunReason = "interrupted"
	// ReasonOther is one without a code of its own; the log has it.
	ReasonOther RunReason = "other"
)

// RunOutcome is what became of a scheduled run.
type RunOutcome struct {
	Result RunResult `json:"result"`
	// ReportID is the report the run started, empty when it did not get that far.
	ReportID string `json:"reportId,omitempty"`
	// Due is when the run should have started.
	Due *time.Time `json:"due,omitempty"`
	// Reason is set on a failed run, and the values its text has: the time limit
	// of ReasonTookTooLong and the place of ReasonNotWritable.
	Reason  RunReason `json:"reason,omitempty"`
	Minutes float64   `json:"minutes,omitempty"`
	Path    string    `json:"path,omitempty"`
}

var (
	errGroupUnavailable = errors.New("the device group is unavailable")
	errInterrupted      = errors.New("seed stopped before the report was finished")
)

// timeLimitError is a report that took longer than it may.
type timeLimitError struct {
	after time.Duration
	cause error
}

func (e *timeLimitError) Error() string { return fmt.Sprintf("stopped after %s: %v", e.after, e.cause) }
func (e *timeLimitError) Unwrap() error { return e.cause }

// failedRun is the outcome of a run that cause stopped.
func failedRun(cause error) *RunOutcome {
	o := &RunOutcome{Result: RunFailed, Reason: ReasonOther}
	var limit *timeLimitError
	switch {
	case errors.Is(cause, reporttext.ErrLanguage):
		o.Reason = ReasonNoLanguage
	case errors.Is(cause, errGroupUnavailable):
		o.Reason = ReasonGroupUnavailable
	case errors.Is(cause, errInterrupted):
		o.Reason = ReasonInterrupted
	case errors.As(cause, &limit):
		o.Reason, o.Minutes = ReasonTookTooLong, limit.after.Minutes()
	case isDiskFull(cause):
		o.Reason = ReasonDiskFull
	default:
		known := classify.Cause(cause)
		if known == nil || known.Text == nil {
			break
		}
		path, named := known.Text.Values["path"].(string)
		if named && (known.Text.Code == classify.TextAccessDenied || known.Text.Code == classify.TextReadOnly) {
			o.Reason, o.Path = ReasonNotWritable, path
		}
	}
	return o
}

// AlertWriter raises the alert for a schedule whose run failed.
type AlertWriter interface {
	Create(ctx context.Context, alert *alerts.Alert) error
}

// SetAlertWriter installs the writer of the alert for a failed run. The server
// builds it after the cmd layer built this component, as with SetEntitlement.
func (s *SchedulerService) SetAlertWriter(writer func() AlertWriter) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.alerts = writer
}

// began notes that the run of schedule started, and moves its next run on. It
// reports whether the run's end is worth waiting for.
func (s *SchedulerService) began(ctx context.Context, schedule *ScheduledReport, reportID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Stamp the entry that is live now, not the one that was due: an edit made
	// while the report was queued replaced it, and saving the old copy would
	// revert the edit. A deleted schedule is not saved at all, because the
	// upsert would bring its row back.
	live, ok := s.schedules[schedule.ID]
	if !ok {
		return false
	}
	due, now := schedule.NextRun, time.Now()
	live.LastRun = &now
	live.NextRun = calculateNextRun(&live.Schedule, now)
	live.UpdatedAt = now
	live.Outcome = nil
	if live.Enabled {
		live.Outcome = &RunOutcome{Result: RunRunning, ReportID: reportID, Due: due}
	}
	if err := s.saveSchedule(ctx, live); err != nil {
		logging.GetLogger().ErrorContext(ctx, "saving scheduled report failed",
			"event", "report.schedule.save_failed", "schedule_id", schedule.ID, "error", err)
	}
	return live.Enabled
}

// ended notes how the run that started reportID went. The lock is held to the
// end, so that a schedule cannot be deleted or switched off between the check
// that it still waits for this run and the alert.
func (s *SchedulerService) ended(ctx context.Context, id, reportID string, cause error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	live, ok := s.schedules[id]
	if !ok || !live.Enabled || live.Outcome == nil || live.Outcome.Result != RunRunning ||
		live.Outcome.ReportID != reportID {
		return
	}
	logger := logging.GetLogger()
	finished := *live
	switch {
	case errors.Is(cause, errReportDeleted):
		finished.Outcome = nil
	case cause != nil:
		logger.ErrorContext(ctx, "scheduled report failed",
			"event", "report.schedule.failed", "schedule_id", id, "error", cause)
		finished.Outcome = failedRun(cause)
	default:
		finished.Outcome = &RunOutcome{Result: RunWorked}
	}
	if finished.Outcome != nil {
		finished.Outcome.ReportID, finished.Outcome.Due = reportID, live.Outcome.Due
	}
	stored, err := s.repo.FinishRun(ctx, &finished, reportID)
	if err != nil {
		logger.ErrorContext(ctx, "saving scheduled report failed",
			"event", "report.schedule.save_failed", "schedule_id", id, "error", err)
	}
	if err == nil && !stored {
		return
	}
	live.Outcome = finished.Outcome
	if live.Outcome != nil && live.Outcome.Result == RunFailed {
		s.raise(ctx, live)
	}
}

// raise raises the alert for a schedule whose run failed, unless it is still
// open from an earlier failure. The alert leaves the reason out: a later failure
// can have another one, and the schedule under Reports shows the latest.
func (s *SchedulerService) raise(ctx context.Context, sr *ScheduledReport) {
	if s.alerts == nil {
		return
	}
	writer := s.alerts()
	if writer == nil {
		return
	}
	// Two strings, which json.Marshal cannot fail on.
	evidence, _ := json.Marshal(alerts.ReportScheduleEvidence{ScheduleID: sr.ID, Name: sr.Name})
	err := writer.Create(ctx, &alerts.Alert{
		Type:      alerts.TypeSystem,
		Severity:  alerts.SeverityWarning,
		Title:     fmt.Sprintf("Scheduled report %q failed", sr.Name),
		Message:   "Open Reports in Seed: the schedule shows why its last run failed and what to do.",
		Source:    "reports",
		Rule:      alerts.RuleReportScheduleFailed,
		AnomalyID: alerts.ReportScheduleAlertKey(sr.ID),
		Metadata:  string(evidence),
	})
	if err != nil && !errors.Is(err, alerts.ErrAnomalyAlertOpen) {
		logging.GetLogger().ErrorContext(ctx, "raising the alert for a scheduled report failed",
			"event", "report.schedule.alert_failed", "schedule_id", sr.ID, "error", err)
	}
}
