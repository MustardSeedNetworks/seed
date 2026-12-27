package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/reporting"
)

// ReportScheduleRepository implements reporting.ScheduleRepo over the scheduled_reports table.
// The SQL and row scanning were lifted verbatim from the reporting package
// (services_scheduler.go) when reporting was made I/O-free — Phase 3 slice 1b-v.
type ReportScheduleRepository struct {
	db *DB
}

// NewReportScheduleRepository constructs a ReportScheduleRepository backed by db.
func NewReportScheduleRepository(db *DB) *ReportScheduleRepository {
	return &ReportScheduleRepository{db: db}
}

// Compile-time assertion that the adapter satisfies reporting's port.
var _ reporting.ScheduleRepo = (*ReportScheduleRepository)(nil)

// ListSchedules returns every persisted scheduled report. A row that cannot be
// read is an error, not a skip: the skip hid that no row had ever loaded
// (created_at was scanned into a [time.Time]), so every schedule was dropped on
// restart without a word.
func (r *ReportScheduleRepository) ListSchedules(ctx context.Context) ([]reporting.ScheduledReport, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, name, template, format, schedule_json, parameters_json, recipients_json, enabled, last_run, next_run, created_at, updated_at, group_id, outcome_json
		FROM scheduled_reports
	`)
	if err != nil {
		return nil, fmt.Errorf("querying scheduled reports: %w", err)
	}
	defer rows.Close()

	var schedules []reporting.ScheduledReport
	for rows.Next() {
		sr, scanErr := scanSchedule(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		schedules = append(schedules, *sr)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("iterating scheduled reports: %w", rowsErr)
	}

	return schedules, nil
}

// scanSchedule materializes one scheduled_reports row. The timestamps are
// written as RFC3339 strings (see SaveSchedule) and read back the same way.
func scanSchedule(row interface{ Scan(...any) error }) (*reporting.ScheduledReport, error) {
	var sr reporting.ScheduledReport
	var scheduleJSON, paramsJSON, recipientsJSON, createdAt, updatedAt string
	var lastRun, nextRun, groupID, outcomeJSON *string

	if err := row.Scan(
		&sr.ID,
		&sr.Name,
		&sr.Template,
		&sr.Format,
		&scheduleJSON,
		&paramsJSON,
		&recipientsJSON,
		&sr.Enabled,
		&lastRun,
		&nextRun,
		&createdAt,
		&updatedAt,
		&groupID,
		&outcomeJSON,
	); err != nil {
		return nil, fmt.Errorf("scanning scheduled report: %w", err)
	}

	if err := json.Unmarshal([]byte(scheduleJSON), &sr.Schedule); err != nil {
		return nil, fmt.Errorf("decoding schedule of scheduled report %s: %w", sr.ID, err)
	}
	if groupID != nil {
		sr.GroupID = *groupID
	}
	if outcomeJSON != nil {
		if err := json.Unmarshal([]byte(*outcomeJSON), &sr.Outcome); err != nil {
			return nil, fmt.Errorf("decoding outcome of scheduled report %s: %w", sr.ID, err)
		}
	}
	_ = json.Unmarshal([]byte(paramsJSON), &sr.Parameters)
	_ = json.Unmarshal([]byte(recipientsJSON), &sr.Recipients)

	var err error
	if sr.CreatedAt, err = time.Parse(time.RFC3339, createdAt); err != nil {
		return nil, fmt.Errorf("parsing created_at of scheduled report %s: %w", sr.ID, err)
	}
	if sr.UpdatedAt, err = time.Parse(time.RFC3339, updatedAt); err != nil {
		return nil, fmt.Errorf("parsing updated_at of scheduled report %s: %w", sr.ID, err)
	}
	if lastRun != nil {
		t, _ := time.Parse(time.RFC3339, *lastRun)
		sr.LastRun = &t
	}
	if nextRun != nil {
		t, _ := time.Parse(time.RFC3339, *nextRun)
		sr.NextRun = &t
	}

	return &sr, nil
}

// outcomeJSON is a run's outcome as it is stored, nil for none.
func outcomeJSON(outcome *reporting.RunOutcome) (sql.NullString, error) {
	if outcome == nil {
		return sql.NullString{}, nil
	}
	data, err := json.Marshal(outcome)
	if err != nil {
		return sql.NullString{}, fmt.Errorf("encoding outcome of scheduled report: %w", err)
	}
	return sql.NullString{String: string(data), Valid: true}, nil
}

// SaveSchedule upserts a scheduled-report row, and resolves the alert of one that
// is switched off.
func (r *ReportScheduleRepository) SaveSchedule(ctx context.Context, sr *reporting.ScheduledReport) error {
	scheduleJSON, _ := json.Marshal(sr.Schedule)
	paramsJSON, _ := json.Marshal(sr.Parameters)
	recipientsJSON, _ := json.Marshal(sr.Recipients)

	var lastRun, nextRun *string
	if sr.LastRun != nil {
		t := sr.LastRun.Format(time.RFC3339)
		lastRun = &t
	}
	if sr.NextRun != nil {
		t := sr.NextRun.Format(time.RFC3339)
		nextRun = &t
	}

	var groupID *string
	if sr.GroupID != "" {
		groupID = &sr.GroupID
	}

	outcome, err := outcomeJSON(sr.Outcome)
	if err != nil {
		return err
	}

	err = r.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, execErr := tx.ExecContext(ctx, `
			INSERT OR REPLACE INTO scheduled_reports (id, name, template, format, schedule_json, parameters_json, recipients_json, enabled, last_run, next_run, created_at, updated_at, group_id, outcome_json)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`,
			sr.ID, sr.Name, sr.Template, sr.Format, string(scheduleJSON), string(paramsJSON), string(recipientsJSON),
			sr.Enabled, lastRun, nextRun, sr.CreatedAt.Format(time.RFC3339), sr.UpdatedAt.Format(time.RFC3339),
			groupID, outcome,
		); execErr != nil {
			return execErr
		}
		if sr.Enabled {
			return nil
		}
		return resolveScheduleAlert(ctx, tx, sr.ID)
	})
	if isForeignKeyConstraintError(err) {
		return fmt.Errorf("%w: groupId does not name a device group", reporting.ErrInvalidSchedule)
	}
	if err != nil {
		return fmt.Errorf("saving scheduled report: %w", err)
	}

	return nil
}

// FinishRun implements [reporting.ScheduleRepo].
func (r *ReportScheduleRepository) FinishRun(
	ctx context.Context, sr *reporting.ScheduledReport, reportID string,
) (bool, error) {
	outcome, err := outcomeJSON(sr.Outcome)
	if err != nil {
		return false, err
	}
	stored := false
	err = r.db.WithTx(ctx, func(tx *sql.Tx) error {
		result, execErr := tx.ExecContext(ctx, `
			UPDATE scheduled_reports SET outcome_json = ?
			WHERE id = ? AND enabled = 1 AND outcome_json ->> '$.result' = ?
				AND COALESCE(outcome_json ->> '$.reportId', '') = ?
		`, outcome, sr.ID, reporting.RunRunning, reportID)
		if execErr != nil {
			return execErr
		}
		changed, execErr := result.RowsAffected()
		if execErr != nil {
			return execErr
		}
		stored = changed > 0
		if !stored || sr.Outcome == nil || sr.Outcome.Result != reporting.RunWorked {
			return nil
		}
		return resolveScheduleAlert(ctx, tx, sr.ID)
	})
	if err != nil {
		return false, fmt.Errorf("saving outcome of scheduled report: %w", err)
	}
	return stored, nil
}

// DeleteSchedule removes a scheduled-report row and resolves its alert.
func (r *ReportScheduleRepository) DeleteSchedule(ctx context.Context, id string) error {
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM scheduled_reports WHERE id = ?", id); err != nil {
			return err
		}
		return resolveScheduleAlert(ctx, tx, id)
	})
	if err != nil {
		return fmt.Errorf("deleting scheduled report: %w", err)
	}
	return nil
}

// resolveScheduleAlert resolves the open alert of a schedule whose run failed.
func resolveScheduleAlert(ctx context.Context, tx *sql.Tx, scheduleID string) error {
	_, err := tx.ExecContext(ctx,
		"UPDATE alerts SET resolved = 1, resolved_at = ? WHERE resolved = 0 AND anomaly_id = ?",
		time.Now().UTC().Format(time.RFC3339), alerts.ReportScheduleAlertKey(scheduleID))
	return err
}
