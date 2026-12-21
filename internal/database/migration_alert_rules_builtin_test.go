package database_test

// 00049 seeds the built-in listener rules as alert_rules rows. A fresh
// install gets them enabled; an install that already ran an enabled operator
// rule had the built-ins switched off, so they arrive disabled; an operator
// row of the same name is kept.

import (
	"context"
	"database/sql"
	"testing"
)

func TestMigration00049SeedsBuiltinAlertRules(t *testing.T) {
	t.Parallel()

	const insertRule = `INSERT INTO alert_rules (name, enabled, match_kind, alert_type, alert_severity,
		alert_title, alert_message, created_at, updated_at)
		VALUES (?, ?, 'syslog-udp', 'system', 'warning', 'mine', 'm', '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z')`

	tests := []struct {
		name        string
		seed        [][2]any // name, enabled
		wantEnabled int
		wantRows    int
		wantTitle   string // the title of "Syslog error" after the migration
	}{
		{name: "empty table", wantEnabled: 6, wantRows: 6, wantTitle: "Syslog {{.Severity}} from {{.SourceAddr}}"},
		{
			name: "only disabled operator rules", seed: [][2]any{{"quiet", 0}},
			wantEnabled: 6, wantRows: 7, wantTitle: "Syslog {{.Severity}} from {{.SourceAddr}}",
		},
		{
			name: "an enabled operator rule", seed: [][2]any{{"mine", 1}},
			wantEnabled: 1, wantRows: 7, wantTitle: "Syslog {{.Severity}} from {{.SourceAddr}}",
		},
		{
			name: "operator row with a built-in name", seed: [][2]any{{"Syslog error", 1}},
			wantEnabled: 1, wantRows: 6, wantTitle: "mine",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			db := migrateTo(t, 48)
			ctx := context.Background()
			for _, r := range tt.seed {
				if _, err := db.ExecContext(ctx, insertRule, r[0], r[1]); err != nil {
					t.Fatalf("seed %v: %v", r, err)
				}
			}

			upTo(t, db, 49)

			requireBuiltinRules(t, db, tt.wantRows, tt.wantEnabled, tt.wantTitle)
		})
	}
}

// requireBuiltinRules checks the alert_rules row count, how many are enabled,
// and the title of the "Syslog error" row.
func requireBuiltinRules(t *testing.T, db *sql.DB, wantRows, wantEnabled int, wantTitle string) {
	t.Helper()
	ctx := context.Background()
	var rows, enabled int
	if err := db.QueryRowContext(ctx,
		`SELECT count(*), coalesce(sum(enabled), 0) FROM alert_rules`).Scan(&rows, &enabled); err != nil {
		t.Fatalf("count: %v", err)
	}
	if rows != wantRows || enabled != wantEnabled {
		t.Errorf("rows=%d enabled=%d, want rows=%d enabled=%d", rows, enabled, wantRows, wantEnabled)
	}
	var title string
	if err := db.QueryRowContext(ctx,
		`SELECT alert_title FROM alert_rules WHERE name = 'Syslog error'`).Scan(&title); err != nil {
		t.Fatalf("title: %v", err)
	}
	if title != wantTitle {
		t.Errorf("Syslog error title = %q, want %q", title, wantTitle)
	}
}
