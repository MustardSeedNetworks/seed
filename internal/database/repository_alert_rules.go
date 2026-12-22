package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
)

// errUnknownRuleGroup is a rule naming a device group that does not exist. Its
// "alert_rules:" prefix makes it a validation error at the use-case boundary.
var errUnknownRuleGroup = errors.New("alert_rules: groupId does not name a device group")

// AlertRulesRepository owns CRUD over alert_rules.
type AlertRulesRepository struct {
	db *DB
}

// validateRule enforces invariants both Create and Update need.
// Time-window validation (#1379): threshold > 1 requires a window;
// negative values are nonsense for either field. ThresholdCount == 0
// is normalized to 1 in-place so callers (handlers, tests) that
// don't think about windowing don't need to set the field.
func validateRule(rule *alerts.Rule) error {
	if rule.Name == "" {
		return errors.New("alert_rules: Name required")
	}
	if rule.AlertType == "" || rule.AlertSeverity == "" {
		return errors.New("alert_rules: AlertType + AlertSeverity required")
	}
	if rule.AlertTitle == "" {
		return errors.New("alert_rules: AlertTitle required")
	}
	if rule.WindowSeconds < 0 {
		return errors.New("alert_rules: WindowSeconds must be >= 0")
	}
	if rule.ThresholdCount == 0 {
		rule.ThresholdCount = 1
	}
	if rule.ThresholdCount < 1 {
		return errors.New("alert_rules: ThresholdCount must be >= 1")
	}
	if rule.ThresholdCount > 1 && rule.WindowSeconds <= 0 {
		return errors.New("alert_rules: ThresholdCount > 1 requires WindowSeconds > 0")
	}
	return nil
}

// Create inserts a new rule.
func (r *AlertRulesRepository) Create(ctx context.Context, rule *alerts.Rule) error {
	if err := validateRule(rule); err != nil {
		return err
	}
	return insertRule(ctx, r.db.Exec, rule, time.Now().UTC())
}

// AlertRulesAuditResource is the audit_log resource type of a rule-set
// replacement.
const AlertRulesAuditResource = "alert_rules"

// ReplaceAll makes rules the whole rule set (D-SEED-172): every rule is
// validated first, then one transaction deletes every row, inserts the new
// set and records the audit entry by (its user, address and agent) with the
// counts before and after, so a bad rule anywhere in it changes nothing. It
// returns how many rows the set replaced. The IDs and timestamps of rules
// are overwritten.
func (r *AlertRulesRepository) ReplaceAll(ctx context.Context, rules []*alerts.Rule, by AuditLogEntry) (int, error) {
	names := make(map[string]bool, len(rules))
	for i, rule := range rules {
		if err := validateRule(rule); err != nil {
			return 0, fmt.Errorf("%w (rule %d)", err, i+1)
		}
		if names[rule.Name] {
			return 0, fmt.Errorf("alert_rules: Name %q is used twice", rule.Name)
		}
		names[rule.Name] = true
	}
	var replaced int
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM alert_rules`).Scan(&replaced); err != nil {
			return fmt.Errorf("count alert_rules: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM alert_rules`); err != nil {
			return fmt.Errorf("clear alert_rules: %w", err)
		}
		now := time.Now().UTC()
		for _, rule := range rules {
			if err := insertRule(ctx, tx.ExecContext, rule, now); err != nil {
				return err
			}
		}
		by.Action = "alert_rules.replace"
		by.ResourceType = AlertRulesAuditResource
		by.OldValueJSON = fmt.Sprintf(`{"count":%d}`, replaced)
		by.NewValueJSON = fmt.Sprintf(`{"count":%d}`, len(rules))
		by.Timestamp = now
		return recordAuditLog(ctx, tx.ExecContext, &by)
	})
	return replaced, err
}

// insertRule writes one validated rule through exec and sets its ID and
// timestamps.
func insertRule(
	ctx context.Context,
	exec func(context.Context, string, ...any) (sql.Result, error),
	rule *alerts.Rule,
	now time.Time,
) error {
	rule.CreatedAt = now
	rule.UpdatedAt = now
	enabled := 0
	if rule.Enabled {
		enabled = 1
	}
	res, err := exec(ctx, `
		INSERT INTO alert_rules
		  (name, enabled, match_kind, match_severity, match_payload_contains,
		   alert_type, alert_severity, alert_title, alert_message,
		   window_seconds, threshold_count, group_id,
		   created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		rule.Name, enabled,
		toNullString(rule.MatchKind),
		toNullString(rule.MatchSeverity),
		toNullString(rule.MatchPayloadContains),
		rule.AlertType, rule.AlertSeverity,
		rule.AlertTitle, rule.AlertMessage,
		rule.WindowSeconds, rule.ThresholdCount, toNullString(rule.GroupID),
		now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano),
	)
	if isForeignKeyConstraintError(err) {
		return errUnknownRuleGroup
	}
	if err != nil {
		return fmt.Errorf("create alert_rule: %w", err)
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		rule.ID = id
	}
	return nil
}

// Get returns the rule with the given id.
func (r *AlertRulesRepository) Get(ctx context.Context, id int64) (*alerts.Rule, error) {
	row := r.db.QueryRow(ctx, `
		SELECT id, name, enabled, match_kind, match_severity, match_payload_contains,
		       alert_type, alert_severity, alert_title, alert_message,
		       window_seconds, threshold_count, group_id,
		       created_at, updated_at
		FROM alert_rules WHERE id = ?
	`, id)
	return scanAlertRule(row.Scan)
}

// List returns every rule ordered by id ascending so the pipeline
// applies rules in a deterministic order. enabledOnly filters out
// disabled rows (the pipeline uses true; the operator UI uses false).
func (r *AlertRulesRepository) List(ctx context.Context, enabledOnly bool) ([]*alerts.Rule, error) {
	query := `
		SELECT id, name, enabled, match_kind, match_severity, match_payload_contains,
		       alert_type, alert_severity, alert_title, alert_message,
		       window_seconds, threshold_count, group_id,
		       created_at, updated_at
		FROM alert_rules
	`
	if enabledOnly {
		query += ` WHERE enabled = 1`
	}
	query += ` ORDER BY id ASC`

	return queryRows(ctx, r.db, query, nil, scanAlertRule, "list alert_rules")
}

// Update replaces every writable field on the rule. Returns
// alerts.ErrRuleNotFound when id doesn't exist.
func (r *AlertRulesRepository) Update(ctx context.Context, rule *alerts.Rule) error {
	if rule.ID == 0 {
		return errors.New("alert_rules: ID required for Update")
	}
	if err := validateRule(rule); err != nil {
		return err
	}
	enabled := 0
	if rule.Enabled {
		enabled = 1
	}
	res, err := r.db.Exec(ctx, `
		UPDATE alert_rules SET
			name = ?, enabled = ?,
			match_kind = ?, match_severity = ?, match_payload_contains = ?,
			alert_type = ?, alert_severity = ?, alert_title = ?, alert_message = ?,
			window_seconds = ?, threshold_count = ?, group_id = ?,
			updated_at = ?
		WHERE id = ?
	`,
		rule.Name, enabled,
		toNullString(rule.MatchKind),
		toNullString(rule.MatchSeverity),
		toNullString(rule.MatchPayloadContains),
		rule.AlertType, rule.AlertSeverity,
		rule.AlertTitle, rule.AlertMessage,
		rule.WindowSeconds, rule.ThresholdCount, toNullString(rule.GroupID),
		time.Now().UTC().Format(time.RFC3339Nano),
		rule.ID,
	)
	if isForeignKeyConstraintError(err) {
		return errUnknownRuleGroup
	}
	if err != nil {
		return fmt.Errorf("update alert_rule: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return alerts.ErrRuleNotFound
	}
	return nil
}

// Delete removes a rule by id.
func (r *AlertRulesRepository) Delete(ctx context.Context, id int64) error {
	res, err := r.db.Exec(ctx, `DELETE FROM alert_rules WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete alert_rule: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return alerts.ErrRuleNotFound
	}
	return nil
}

func scanAlertRule(scan func(...any) error) (*alerts.Rule, error) {
	var (
		rule         alerts.Rule
		enabledInt   int
		matchKind    sql.NullString
		matchSev     sql.NullString
		matchPayload sql.NullString
		groupID      sql.NullString
		createdStr   string
		updatedStr   string
	)
	err := scan(
		&rule.ID, &rule.Name, &enabledInt,
		&matchKind, &matchSev, &matchPayload,
		&rule.AlertType, &rule.AlertSeverity,
		&rule.AlertTitle, &rule.AlertMessage,
		&rule.WindowSeconds, &rule.ThresholdCount, &groupID,
		&createdStr, &updatedStr,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, alerts.ErrRuleNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan alert_rule: %w", err)
	}
	rule.Enabled = enabledInt != 0
	if matchKind.Valid {
		rule.MatchKind = matchKind.String
	}
	if matchSev.Valid {
		rule.MatchSeverity = matchSev.String
	}
	if matchPayload.Valid {
		rule.MatchPayloadContains = matchPayload.String
	}
	rule.GroupID = groupID.String
	if parsed, perr := time.Parse(time.RFC3339Nano, createdStr); perr == nil {
		rule.CreatedAt = parsed
	}
	if parsed, perr := time.Parse(time.RFC3339Nano, updatedStr); perr == nil {
		rule.UpdatedAt = parsed
	}
	return &rule, nil
}
