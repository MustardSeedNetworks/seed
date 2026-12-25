// SPDX-License-Identifier: BUSL-1.1

package database_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
)

const auditText = `SELECT COALESCE(group_concat(action || ':' || COALESCE(user, '-') || ':' || timestamp, ' '), '')
	FROM (SELECT action, user, timestamp FROM audit_log ORDER BY id)`

func auditRow(action, at string) string {
	return fmt.Sprintf(`INSERT INTO audit_log (action, user, timestamp) VALUES ('%s', 'ann', '%s');`, action, at)
}

func TestCarryAuditLog(t *testing.T) {
	t.Parallel()
	shared := auditRow("a", "t1") + auditRow("b", "t2")
	tests := []struct {
		name           string
		older, current string
		want           string
		added          int64
	}{
		{
			"entries since the copy", shared, shared + auditRow("d", "t3") + auditRow("c", "t4"),
			"a:ann:t1 b:ann:t2 d:ann:t3 c:ann:t4", 2,
		},
		{"nothing new", shared, shared, "a:ann:t1 b:ann:t2", 0},
		{
			"the same thing twice in one second", shared, shared + auditRow("b", "t2"),
			"a:ann:t1 b:ann:t2 b:ann:t2", 1,
		},
		{"entries the current log no longer has", shared, auditRow("c", "t3"), "a:ann:t1 b:ann:t2 c:ann:t3", 1},
		{
			"another machine's backup", auditRow("x", "t0") + auditRow("y", "t5"), shared,
			"x:ann:t0 y:ann:t5 a:ann:t1 b:ann:t2", 2,
		},
		{
			"no user recorded", `INSERT INTO audit_log (action, timestamp) VALUES ('n', 't1')`,
			`INSERT INTO audit_log (action, timestamp) VALUES ('n', 't1'), ('n', 't2')`, "n:-:t1 n::t2", 1,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pair := newAccessPair(t)
			run(t, pair.older, `DELETE FROM audit_log;`+tt.older)
			run(t, pair.current, `DELETE FROM audit_log;`+tt.current)
			before, err := os.ReadFile(pair.current)
			require.NoError(t, err)

			added, err := database.CarryAuditLog(t.Context(), pair.older, pair.current, t.TempDir())
			require.NoError(t, err)
			assert.Equal(t, tt.added, added)
			assert.Equal(t, tt.want, one(t, pair.older, auditText))

			again, err := database.CarryAuditLog(t.Context(), pair.older, pair.current, t.TempDir())
			require.NoError(t, err)
			assert.Zero(t, again, "a second call added entries")
			after, err := os.ReadFile(pair.current)
			require.NoError(t, err)
			assert.Equal(t, before, after, "the current database was written")
		})
	}
}

// TestCarryAuditLogTakesNullForEmpty: an entry is the same one whether a release
// stored nothing as NULL or as empty text.
func TestCarryAuditLogTakesNullForEmpty(t *testing.T) {
	t.Parallel()
	const (
		null  = `INSERT INTO audit_log (action, timestamp) VALUES ('n', 't1');`
		empty = `INSERT INTO audit_log (action, user, resource_type, resource_id, old_value_json, new_value_json,
			ip_address, user_agent, timestamp) VALUES ('n', '', '', '', '', '', '', '', 't1');`
	)
	for name, tt := range map[string]struct {
		older, current string
		added          int64
	}{
		"NULL in the older log":   {null, empty, 0},
		"NULL in the current log": {empty, null, 0},
		"one of each":             {null + empty, empty + null + null, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pair := newAccessPair(t)
			run(t, pair.older, `DELETE FROM audit_log;`+tt.older)
			run(t, pair.current, `DELETE FROM audit_log;`+tt.current)
			added, err := database.CarryAuditLog(t.Context(), pair.older, pair.current, t.TempDir())
			require.NoError(t, err)
			assert.Equal(t, tt.added, added)
		})
	}
}

// TestCarryAuditLogKnowsEveryColumn: a column added to the log must be carried
// over too, where the older database has it.
func TestCarryAuditLogKnowsEveryColumn(t *testing.T) {
	t.Parallel()
	assert.Equal(
		t,
		"id,action,user,resource_type,resource_id,old_value_json,new_value_json,ip_address,user_agent,timestamp",
		one(t, dbtest.Path(t), `SELECT group_concat(name) FROM pragma_table_info('audit_log')`),
		"add the column to carryAuditLog",
	)
}

func TestCarryAuditLogFromAnUnreadableDatabase(t *testing.T) {
	t.Parallel()
	pair := newAccessPair(t)
	_, err := database.CarryAuditLog(t.Context(), pair.older, filepath.Join(t.TempDir(), "missing.db"), t.TempDir())
	require.Error(t, err)
}

// TestCarryLargeAuditLog: matching must not compare every entry with every
// other; at this size that takes minutes.
func TestCarryLargeAuditLog(t *testing.T) {
	t.Parallel()
	pair := newAccessPair(t)
	fill := func(n int) string {
		return fmt.Sprintf(`DELETE FROM audit_log;
			WITH RECURSIVE i(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM i WHERE n < %d)
			INSERT INTO audit_log (action, user, timestamp) SELECT 'a' || (n %% 7), 'ann', 't' || (n / 3) FROM i`, n)
	}
	run(t, pair.older, fill(39_999))
	run(t, pair.current, fill(41_000))
	other := dbtest.Path(t)
	run(t, other, `DELETE FROM audit_log`)
	for path, want := range map[string]int64{pair.older: 1001, other: 41_000} {
		added, err := database.CarryAuditLog(t.Context(), path, pair.current, t.TempDir())
		require.NoError(t, err)
		assert.Equal(t, want, added)
	}
}

// A release before schema 55 wrote a webhook's whole address. The same entry is
// not added again for that, and neither log keeps the address, whichever of the
// two it was in.
func TestCarryAuditLogShortensWebhookAddresses(t *testing.T) {
	t.Parallel()
	entry := func(url, at string) string {
		return fmt.Sprintf(`INSERT INTO audit_log (action, new_value_json, timestamp) VALUES
			('config.settings.updated', '{"alerts":{"webhook":{"url":"%s"}},"pad":"%s"}', '%s');`,
			url, strings.Repeat("x", 6000), at)
	}
	const whole, host = "https://u:p@hooks.example/SENTINEL", "https://hooks.example"
	for name, tt := range map[string]struct{ older, current string }{
		"an undone update":     {entry(whole, "t1"), entry(host, "t1") + entry(host, "t2")},
		"an update made again": {entry(host, "t1"), entry(whole, "t1") + entry(whole, "t2")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pair := newAccessPair(t)
			run(t, pair.older, `DELETE FROM audit_log;`+tt.older)
			run(t, pair.current, `DELETE FROM audit_log;`+tt.current)
			added, err := database.CarryAuditLog(t.Context(), pair.older, pair.current, t.TempDir())
			require.NoError(t, err)
			assert.EqualValues(t, 1, added)
			assert.Equal(t, "t1 "+host+" t2 "+host, one(t, pair.older, `SELECT group_concat(timestamp || ' ' ||
				(new_value_json ->> '$.alerts.webhook.url'), ' ') FROM (SELECT timestamp, new_value_json FROM audit_log ORDER BY id)`))
			file, err := os.ReadFile(pair.older)
			require.NoError(t, err)
			assert.NotContains(t, string(file), "SENTINEL")
			again, err := database.CarryAuditLog(t.Context(), pair.older, pair.current, t.TempDir())
			require.NoError(t, err)
			assert.Zero(t, again)
		})
	}
}
