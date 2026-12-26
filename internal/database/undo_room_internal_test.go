package database

import (
	"bytes"
	"fmt"
	"os"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/stretchr/testify/require"
	sqlite3 "modernc.org/sqlite/lib"
)

// The update is refused only for what it is known to need, and changes nothing.
func TestAnUpdateThatCouldNotBeUndoneChangesNothing(t *testing.T) {
	t.Parallel()
	path := previousDatabase(t)
	dsn := "file:" + sqliteURIPath(path) + "?_pragma=foreign_keys(0)"
	before, err := os.ReadFile(path)
	require.NoError(t, err)

	var asked []uint64
	room := uint64(0)
	copier := newUpgradeCopier(path)
	copier.undoRoom = func(grows uint64) error {
		asked = append(asked, grows)
		if grows > room {
			return &update.NoRoomError{Place: "/var/lib", Need: grows, Free: room}
		}
		return nil
	}
	// Without room for the migration either, the updater still has to hear why.
	enough := copier.free
	copier.free = func(string) (uint64, error) { return 0, nil }
	var refused *update.NoRoomError
	require.ErrorAs(t, migrate(dsn, copier, nil), &refused)
	copier.free = enough
	asked = nil

	err = migrate(dsn, copier, nil)
	require.ErrorAs(t, err, &refused)
	require.Greater(t, len(asked), 1, "the first figure is an upper bound")
	require.Less(t, asked[len(asked)-1], asked[0])
	require.Contains(t, (&OpenError{Path: path, err: err}).Error(), "MB more. Seed did not replace or delete it. "+
		"Your data is untouched, and the previous version goes back on.")
	after, err := os.ReadFile(path)
	require.NoError(t, err)
	require.True(t, bytes.Equal(before, after), "the database is as it was")
	copies, err := copier.existing()
	require.NoError(t, err)
	require.Empty(t, copies)

	room = refused.Need
	require.NoError(t, migrate(dsn, copier, nil), "the room the refusal names is enough")
}

// A figure can be too small. A migration that then fills the disk leaves what was
// there before it, and takes its own share of the disk back: undoing the update
// needs that.
func TestAMigrationThatFillsTheDiskGivesItBack(t *testing.T) {
	t.Parallel()
	path := previousDatabase(t)
	conn := openRaw(t, path)
	for _, sql := range []string{
		// The first pending migration indexes these.
		`WITH RECURSIVE c(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM c WHERE i < 20000)
			INSERT INTO snmp_observations (target_id, kind, observed_at, payload_json, ingested_at)
			SELECT 'target ' || i, 'kind', i, '{}', '' FROM c`,
		"VACUUM", // or it lives on the free pages
	} {
		_, err := conn.ExecContext(t.Context(), sql)
		require.NoError(t, err)
	}
	pages := scalar[int64](t, conn, "SELECT page_count FROM pragma_page_count")
	require.NoError(t, conn.Close())
	dsn := migrateDSN("file:"+sqliteURIPath(path)+"?_txlock=immediate") +
		fmt.Sprintf("&_pragma=max_page_count(%d)", pages+2)

	copier := newUpgradeCopier(path)
	copier.undoRoom = func(uint64) error { return nil }
	err := migrate(dsn, copier, nil)
	require.Equal(t, sqlite3.SQLITE_FULL, resultCode(err), "%v", err)

	logged, err := fileSize(path + walSuffix)
	require.NoError(t, err)
	require.Zero(t, logged, "the log of the failed migration is gone")
	size, err := fileSize(path)
	require.NoError(t, err)
	require.LessOrEqual(t, size, (pages+2)*scalar[int64](t, openRaw(t, path), "SELECT page_size FROM pragma_page_size"))

	made := copies(t, path)
	require.Len(t, made, 1)
	for _, database := range []string{path, restoreCopy(t, made[0])} {
		require.Equal(
			t,
			1,
			scalar[int](t, openRaw(t, database), "SELECT COUNT(*) FROM users WHERE username = 'keeper'"),
		)
	}
	require.Equal(t, int64(previousSchema),
		scalar[int64](t, openRaw(t, restoreCopy(t, made[0])), "SELECT MAX(version_id) FROM goose_db_version"))
	require.NoError(
		t,
		migrate(migrateDSN("file:"+sqliteURIPath(path)+"?_txlock=immediate"), newUpgradeCopier(path), nil),
		"with room it goes on",
	)
}
