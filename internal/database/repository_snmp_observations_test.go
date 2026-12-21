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

// The replay primes every target from its newest observation of a kind
// (D-SEED-168): one row per target, the newest one (the higher id on a tie),
// nothing for a target that never reported the kind.
func TestSNMPObservationsLatestPerTarget(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := dbtest.Open(t)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := db.Exec(ctx, `
		INSERT INTO polling_targets (id, name, ip_address, created_at, updated_at) VALUES
		('sw1', 'sw1', '192.0.2.1', ?, ?), ('sw2', 'sw2', '192.0.2.2', ?, ?), ('sw3', 'sw3', '192.0.2.3', ?, ?)`,
		now, now, now, now, now, now)
	require.NoError(t, err)
	at := func(minutes int) string {
		return time.Now().UTC().Add(time.Duration(minutes) * time.Minute).Format(time.RFC3339Nano)
	}
	_, err = db.Exec(ctx, `
		INSERT INTO snmp_observations (target_id, kind, observed_at, payload_json, ingested_at) VALUES
		('sw1', 'if_table', ?, 'sw1-old', ?),
		('sw1', 'if_table', ?, 'sw1-new', ?),
		('sw1', 'stp', ?, 'sw1-stp', ?),
		('sw2', 'if_table', ?, 'sw2-tie-a', ?),
		('sw2', 'if_table', ?, 'sw2-tie-b', ?),
		('sw3', 'stp', ?, 'sw3-stp', ?)`,
		at(-2), now, at(-1), now, at(0), now, at(-1), now, at(-1), now, at(0), now)
	require.NoError(t, err)

	got, err := db.SNMPObservations().LatestPerTarget(ctx, "if_table")
	require.NoError(t, err)
	payloads := make(map[string]string, len(got))
	for _, o := range got {
		payloads[o.TargetID] = o.PayloadJSON
	}
	require.Equal(t, map[string]string{"sw1": "sw1-new", "sw2": "sw2-tie-b"}, payloads)
}

// Each target's lookup is a seek on idx_snmp_observations_latest, never a
// walk of the table: on seed-probe's 2.3-million-row table the walk took
// 87 s per kind and held start-up for ten minutes (D-SEED-164).
func TestSNMPObservationsLatestPerTargetSeeksTheIndex(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := dbtest.Open(t)
	rows, err := db.Query(ctx, `EXPLAIN QUERY PLAN
		SELECT o.id FROM polling_targets pt
		JOIN snmp_observations o ON o.id = (
			SELECT latest.id FROM snmp_observations latest
			WHERE latest.client_id = pt.client_id AND latest.target_id = pt.id AND latest.kind = ?
			ORDER BY latest.observed_at DESC, latest.id DESC LIMIT 1
		)`, "if_table")
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		require.NoError(t, rows.Scan(&id, &parent, &unused, &detail))
		plan = append(plan, detail)
	}
	require.NoError(t, rows.Err())
	require.Contains(t, plan,
		"SEARCH latest USING COVERING INDEX idx_snmp_observations_latest (client_id=? AND target_id=? AND kind=?)")
	for _, step := range plan {
		require.NotContains(t, step, "SCAN latest")
		require.NotContains(t, step, "SCAN o")
	}
}
