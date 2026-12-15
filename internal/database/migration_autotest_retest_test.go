package database_test

// 00044 widens the AutoTest verdict to admit unknown and adds previous_id. The table is rebuilt to
// change its CHECK, so stored records must come through it untouched.

import (
	"context"
	"testing"
)

func TestMigration00044AdmitsUnknownVerdict(t *testing.T) {
	t.Parallel()

	db := migrateTo(t, 43)
	ctx := context.Background()

	const insert = `INSERT INTO autotest_results (id, interface, jack_label, asset_tag, verdict, started_at, duration_ms, stages)
		VALUES (?, 'eth0', 'J1', 'A1', ?, '2026-12-14T12:00:00Z', 10, '[]')`
	if _, err := db.ExecContext(ctx, insert, "kept", "warn"); err != nil {
		t.Fatalf("seed row: %v", err)
	}
	if _, err := db.ExecContext(ctx, insert, "refused", "unknown"); err == nil {
		t.Fatal("00043 schema accepted an unknown verdict")
	}

	upTo(t, db, 44)

	var verdict, label string
	if err := db.QueryRowContext(ctx,
		`SELECT verdict, jack_label FROM autotest_results WHERE id = 'kept'`).Scan(&verdict, &label); err != nil {
		t.Fatalf("read kept row: %v", err)
	}
	if verdict != "warn" || label != "J1" {
		t.Fatalf("kept row = %s/%s, want warn/J1", verdict, label)
	}
	var previous string
	if err := db.QueryRowContext(ctx,
		`SELECT previous_id FROM autotest_results WHERE id = 'kept'`).Scan(&previous); err != nil {
		t.Fatalf("read previous_id: %v", err)
	}
	if previous != "" {
		t.Fatalf("previous_id = %q, want empty for a record from before 00044", previous)
	}
	if _, err := db.ExecContext(ctx, insert, "unknown", "unknown"); err != nil {
		t.Fatalf("unknown verdict refused after 00044: %v", err)
	}
	if _, err := db.ExecContext(ctx, insert, "bogus", "maybe"); err == nil {
		t.Fatal("00044 schema accepted a verdict no run reports")
	}
}
