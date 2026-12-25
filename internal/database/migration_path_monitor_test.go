package database_test

import (
	"bytes"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/support"
)

func storePathMonitorResults(t *testing.T, db *sql.DB) {
	t.Helper()
	for id, row := range map[string]struct{ kind, result string }{
		"one hop": {"path-monitor", `{"target":"example.com","rounds":3,"hops":[{"ttl":1,"addresses":[{"ip":"192.0.2.9","count":3}]}]}`},
		"silent hops first": {"path-monitor", `{"target":"192.0.2.9","rounds":2,"hops":[{"ttl":1,"addresses":[]},` +
			`{"ttl":2,"addresses":[{"ip":"192.0.2.9","count":1}]},{"ttl":3,"addresses":[{"ip":"192.0.2.9","count":1}]}]}`},
		"nobody answered": {"path-monitor", `{"target":"192.0.2.9","rounds":1,"hops":[{"ttl":1,"addresses":null}]}`},
		"kept, a router": {"path-monitor", `{"target":"192.0.2.9","rounds":1,"hops":[{"ttl":1,"addresses":[{"ip":"10.0.0.1","count":1}]},` +
			`{"ttl":2,"addresses":[{"ip":"192.0.2.9","count":1}]}]}`},
		"kept, silence after a router": {"path-monitor", `{"target":"192.0.2.9","rounds":1,"hops":[{"ttl":1,"addresses":[{"ip":"10.0.0.1","count":1}]},` +
			`{"ttl":2,"addresses":[]},{"ttl":3,"addresses":[]}]}`},
		"kept, silence after a router to a name": {"path-monitor", `{"target":"example.com","rounds":1,` +
			`"hops":[{"ttl":1,"addresses":[{"ip":"10.0.0.1","count":1}]},{"ttl":2,"addresses":[]}]}`},
		"kept, only a router": {"path-monitor", `{"target":"192.0.2.9","rounds":1,"hops":[{"ttl":1,"addresses":[{"ip":"10.0.0.1","count":1}]}]}`},
		"kept, no JSON":       {"path-monitor", `{"target`},
		"kept, another kind":  {"discovery", `{"hops":[]}`},
	} {
		_, err := db.ExecContext(t.Context(), `INSERT INTO jobs (id, kind, state, result_json, created_at, updated_at)
			VALUES (?, ?, 'succeeded', ?, '2026-12-22T00:00:00Z', '2026-12-22T00:00:00Z')`, id, row.kind, row.result)
		require.NoError(t, err)
	}
	_, err := db.ExecContext(t.Context(), `INSERT INTO jobs (id, kind, state, created_at, updated_at)
		VALUES ('kept, no result', 'path-monitor', 'failed', '2026-12-22T00:00:00Z', '2026-12-22T00:00:00Z')`)
	require.NoError(t, err)
}

func TestMigration00058DropsPathMonitorResultsWithoutRouters(t *testing.T) {
	t.Parallel()

	db := migrateTo(t, 57)
	storePathMonitorResults(t, db)

	upTo(t, db, 58)

	require.Equal(t, []string{
		"kept, a router", "kept, another kind", "kept, no JSON", "kept, no result", "kept, only a router",
		"kept, silence after a router", "kept, silence after a router to a name",
	},
		queryStrings(t, db, `SELECT id FROM jobs ORDER BY id`))
}

// A backup made before the upgrade brings the old results back.
func TestPathMonitorResultsOfARestoredBackupAreDroppedToo(t *testing.T) {
	t.Parallel()

	from, to := filepath.Join(t.TempDir(), "seed.db"), filepath.Join(t.TempDir(), "seed.db")
	old, err := sql.Open("sqlite", "file:"+from)
	require.NoError(t, err)
	upTo(t, old, 57)
	storePathMonitorResults(t, old)
	require.NoError(t, old.Close())
	var backup bytes.Buffer
	require.NoError(t, support.Backup(&backup, []support.Member{{Entry: support.EntryDatabase, Path: from}},
		support.Origin{}, time.Now()))
	_, err = support.Restore(bytes.NewReader(backup.Bytes()),
		[]support.Target{{Entry: support.EntryDatabase, Path: to}}, securedir.Options{}, nil)
	require.NoError(t, err)

	db, err := database.Open(to)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Jobs().Get(t.Context(), "", "one hop")
	require.ErrorIs(t, err, database.ErrJobNotFound)
	_, err = db.Jobs().Get(t.Context(), "", "kept, a router")
	require.NoError(t, err)
}
