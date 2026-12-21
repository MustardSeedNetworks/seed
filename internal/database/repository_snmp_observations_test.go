package database_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
)

// The purge deletes in batches so a backlog never holds the single writer
// for long (D-SEED-160). More rows than one batch must all go, and the
// count must add up across batches.
func TestSNMPObservationsDeleteOlderThanBatches(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := dbtest.Open(t)
	old := time.Now().UTC().AddDate(0, 0, -3).Format(time.RFC3339Nano)
	fresh := time.Now().UTC().Format(time.RFC3339Nano)

	const oldRows = 120_001
	_, err := db.Exec(ctx, `
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
		INSERT INTO snmp_observations (target_id, kind, observed_at, payload_json, ingested_at)
		SELECT 'sw1', 'if_table', ?, '{}', ? FROM n`, oldRows, old, old)
	require.NoError(t, err)
	_, err = db.Exec(ctx, `
		INSERT INTO snmp_observations (target_id, kind, observed_at, payload_json, ingested_at)
		VALUES ('sw1', 'if_table', ?, '{}', ?)`, fresh, fresh)
	require.NoError(t, err)

	deleted, err := db.SNMPObservations().DeleteOlderThan(ctx, time.Now().UTC().AddDate(0, 0, -2))
	require.NoError(t, err)
	require.Equal(t, int64(oldRows), deleted)

	var left int
	require.NoError(t, db.QueryRow(ctx, `SELECT COUNT(*) FROM snmp_observations`).Scan(&left))
	require.Equal(t, 1, left)
}
