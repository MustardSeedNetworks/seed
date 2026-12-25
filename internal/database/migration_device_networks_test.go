package database_test

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/require"
)

// devicesBefore00059 has a device with three records, as Seeds before 0.240.0 and on
// Windows left them, and next to it records that look alike and are not its own.
const devicesBefore00059 = `
	INSERT INTO devices (id, ip_address, mac_address, hostname, first_seen, last_seen) VALUES
		('uuid-1', '192.0.2.5', '02:00:00:00:00:AB', 'new',  '2026-10-05T00:00:00Z', '2026-12-20T00:00:00Z'),
		('uuid-2', '192.0.2.6', '02:00:00:00:00:AB', 'old',  '2026-08-01T00:00:00Z', '2026-09-01T00:00:00Z'),
		('02:00:00:00:00:ab', '192.0.2.7', '02:00:00:00:00:ab', 'windows', '2026-09-05T00:00:00Z', '2026-11-20T00:00:00Z'),
		('02:00:00:00:00:CD', '192.0.2.8', '02:00:00:00:00:EF', 'under another ID', '2026-09-01T00:00:00Z', '2026-09-02T00:00:00Z'),
		('uuid-3', '192.0.2.9', '02:00:00:00:00:CD', 'its ID is taken', '2026-09-01T00:00:00Z', '2026-09-02T00:00:00Z'),
		('02:00:00:00:00:77', '192.0.2.10', '', 'lost its MAC', '2026-07-01T00:00:00Z', '2026-12-21T00:00:00Z'),
		('uuid-4', '192.0.2.11', '02:00:00:00:00:77', 'has it', '2026-09-01T00:00:00Z', '2026-12-01T00:00:00Z'),
		('uuid-5', '192.0.2.12', NULL, 'never had one', '2026-09-01T00:00:00Z', '2026-09-02T00:00:00Z'),
		('uuid-6', '192.0.2.12', '', 'nor had this',   '2026-09-01T00:00:00Z', '2026-09-02T00:00:00Z'),
		('02:00:00:00:00:99', '192.0.2.13', '02:00:00:00:00:99', 'one record', '2026-09-01T00:00:00Z', '2026-09-02T00:00:00Z');
	INSERT INTO device_vulnerabilities (id, device_id, cve_id, status, detected_at, notes) VALUES
		(1, 'uuid-1', 'CVE-both', 'new', '2026-10-05T00:00:00Z', NULL),
		(2, 'uuid-2', 'CVE-both', 'ignored', '2026-08-02T00:00:00Z', 'accepted'),
		(3, '02:00:00:00:00:ab', 'CVE-both', 'acknowledged', '2026-08-01T00:00:00Z', NULL),
		(4, 'uuid-1', 'CVE-open', 'resolved', '2026-10-05T00:00:00Z', NULL),
		(5, 'uuid-2', 'CVE-open', 'new', '2026-10-06T00:00:00Z', 'a note'),
		(6, 'uuid-2', 'CVE-old', 'acknowledged', '2026-08-02T00:00:00Z', NULL),
		(7, 'uuid-1', 'CVE-new', 'new', '2026-10-05T00:00:00Z', NULL),
		(8, 'uuid-3', 'CVE-both', 'new', '2026-09-01T00:00:00Z', NULL),
		(9, 'uuid-1', 'CVE-notes', 'new', '2026-10-05T00:00:00Z', 'mine'),
		(10, 'uuid-2', 'CVE-notes', 'new', '2026-10-07T00:00:00Z', 'other');
	INSERT INTO vulnerability_status_history (id, vulnerability_id, from_status, to_status, actor, changed_at) VALUES
		(1, 2, 'new', 'ignored', 'admin', '2026-08-03T00:00:00Z'),
		(2, 3, 'new', 'acknowledged', 'admin', '2026-08-04T00:00:00Z'),
		(3, 8, 'new', 'ignored', 'admin', '2026-09-03T00:00:00Z');
	INSERT INTO alerts (id, type, severity, title, message, device_id, created_at) VALUES
		(1, 'x', 'low', 't', 'm', 'uuid-2', '2026-08-03T00:00:00Z'),
		(2, 'x', 'low', 't', 'm', 'uuid-3', '2026-08-03T00:00:00Z'),
		(3, 'x', 'low', 't', 'm', NULL, '2026-08-03T00:00:00Z')`

// rowsOf returns the rows of a query, each as one string.
func rowsOf(t *testing.T, db *sql.DB, query string) []string {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), query)
	require.NoError(t, err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var row string
		require.NoError(t, rows.Scan(&row))
		out = append(out, row)
	}
	require.NoError(t, rows.Err())
	return out
}

func TestMigration00059JoinsTheRecordsOfADevice(t *testing.T) {
	t.Parallel()
	db := migrateTo(t, 58)
	rawExec(t, db, devicesBefore00059)

	upTo(t, db, 59)

	require.Equal(t, []string{
		"02:00:00:00:00:99|02:00:00:00:00:99|one record|2026-09-01T00:00:00Z",
		"02:00:00:00:00:CD|02:00:00:00:00:EF|under another ID|2026-09-01T00:00:00Z",
		"uuid-1|02:00:00:00:00:AB|new|2026-08-01T00:00:00Z",
		"uuid-3|02:00:00:00:00:CD|its ID is taken|2026-09-01T00:00:00Z",
		"uuid-4|02:00:00:00:00:77|has it|2026-07-01T00:00:00Z",
		"uuid-5||never had one|2026-09-01T00:00:00Z",
		"uuid-6||nor had this|2026-09-01T00:00:00Z",
	}, rowsOf(t, db, `SELECT concat_ws('|', id, COALESCE(mac_address, ''), hostname, first_seen) FROM devices ORDER BY id`))
	require.Equal(t, []string{
		"uuid-1|CVE-both|ignored|2026-08-01T00:00:00Z|accepted",
		"uuid-1|CVE-new|new|2026-10-05T00:00:00Z|",
		"uuid-1|CVE-notes|new|2026-10-05T00:00:00Z|mine",
		"uuid-1|CVE-old|acknowledged|2026-08-02T00:00:00Z|",
		"uuid-1|CVE-open|new|2026-10-05T00:00:00Z|a note",
		"uuid-3|CVE-both|new|2026-09-01T00:00:00Z|",
	}, rowsOf(t, db, `SELECT concat_ws('|', device_id, cve_id, status, detected_at, COALESCE(notes, ''))
		FROM device_vulnerabilities ORDER BY device_id, cve_id`))
	require.Equal(
		t,
		[]string{"1|2|ignored", "2|2|acknowledged", "3|8|ignored"},
		rowsOf(
			t,
			db,
			`SELECT concat_ws('|', id, vulnerability_id, to_status) FROM vulnerability_status_history ORDER BY id`,
		),
	)
	require.Equal(t, []string{"uuid-1", "uuid-3", "none"},
		rowsOf(t, db, `SELECT COALESCE(device_id, 'none') FROM alerts ORDER BY id`))
	require.Empty(t, rowsOf(t, db, `SELECT "table" FROM pragma_foreign_key_check`))
	require.Equal(t, []string{"7"}, rowsOf(t, db,
		`SELECT CAST(count(*) AS TEXT) FROM devices WHERE network_id IS NULL AND missed_days = 0`))
}

func TestMigration00059Down(t *testing.T) {
	t.Parallel()
	db := migrateTo(t, 58)
	const schema = `SELECT sql FROM sqlite_schema WHERE sql IS NOT NULL ORDER BY name`
	before := rowsOf(t, db, schema)
	upTo(t, db, 59)
	require.NotEqual(t, before, rowsOf(t, db, schema))
	downTo(t, db, 58)
	require.Equal(t, before, rowsOf(t, db, schema))
}
