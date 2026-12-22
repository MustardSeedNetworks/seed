package database_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/polling/observation"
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
	base := time.Now().UTC()
	at := func(minutes int) string {
		return base.Add(time.Duration(minutes) * time.Minute).Format(time.RFC3339Nano)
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

// List has no unbounded form (D-SEED-169): the zero options are refused, and
// a bound keeps rows observed before it out of the answer.
func TestSNMPObservationsListIsBounded(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := dbtest.Open(t)
	now := time.Now().UTC()
	at := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339Nano) }
	_, err := db.Exec(ctx, `
		INSERT INTO snmp_observations (target_id, kind, observed_at, payload_json, ingested_at) VALUES
		('sw1', 'stp', ?, 'stale', ?),
		('sw1', 'stp', ?, 'before', ?),
		('sw1', 'stp', ?, 'after', ?),
		('sw1', 'if_table', ?, 'other-kind', ?)`,
		at(-72*time.Hour), at(0), at(-2*time.Hour), at(0), at(-time.Minute), at(0), at(-time.Minute), at(0))
	require.NoError(t, err)
	repo := db.SNMPObservations()

	_, err = repo.List(ctx, observation.ListOptions{})
	require.Error(t, err, "the zero options have no bound")

	payloads := func(opts observation.ListOptions) []string {
		t.Helper()
		got, listErr := repo.List(ctx, opts)
		require.NoError(t, listErr)
		out := make([]string, 0, len(got))
		for _, o := range got {
			out = append(out, o.PayloadJSON)
		}
		return out
	}
	require.Equal(t, []string{"after"}, payloads(observation.Since("stp", now.Add(-time.Hour), now, 0)))
	require.Equal(t, []string{"after", "before"}, payloads(observation.Since("stp", time.Time{}, now, 0)),
		"a zero high-water floors at the retention window, which the purge already enforces")
}

// The bounded list is a range seek on observed_at, never a walk of the table:
// kind alone walked seed-probe's 2.35-million-row table for 20-28 s per sparse
// kind (D-SEED-169).
func TestSNMPObservationsListSeeksTheBound(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := dbtest.Open(t)
	rows, err := db.Query(ctx, `EXPLAIN QUERY PLAN
		SELECT id FROM snmp_observations
		WHERE 1=1 AND kind = ? AND observed_at >= ? ORDER BY observed_at DESC LIMIT ?`,
		"stp", time.Now().UTC().Format(time.RFC3339Nano), 500)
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
	require.NotEmpty(t, plan)
	for _, step := range plan {
		require.NotContains(t, step, "SCAN snmp_observations")
	}
}
