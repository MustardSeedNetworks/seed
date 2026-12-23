package database

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestReportsReadOnTheirOwnConnection pins seed#4410: a report's open read takes
// nothing from the pool the rest of Seed reads on, and the reverse. Its
// connection cannot write.
func TestReportsReadOnTheirOwnConnection(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "seed.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	const manyRows = `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 100000) SELECT i FROM n`
	func() {
		held, queryErr := reportReader{db}.Query(ctx, manyRows)
		require.NoError(t, queryErr)
		defer func() { _ = held.Close() }()
		require.True(t, held.Next())
		require.NoError(t, held.Err())
		require.Zero(t, db.readConn.Stats().InUse, "the report took a pooled connection")
	}()

	for range db.readConn.Stats().MaxOpenConnections {
		rows, queryErr := db.Query(ctx, manyRows)
		require.NoError(t, queryErr)
		require.True(t, rows.Next())
		require.NoError(t, rows.Err())
		defer func() { _ = rows.Close() }()
	}
	var devices int
	require.NoError(t, reportReader{db}.QueryRow(ctx, `SELECT COUNT(*) FROM devices`).Scan(&devices))

	_, err = db.reportConn.ExecContext(ctx, `DELETE FROM devices`)
	require.ErrorContains(t, err, "readonly")
}
