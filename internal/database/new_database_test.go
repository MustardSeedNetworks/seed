package database_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database"
)

func markedNew(t *testing.T, path string) bool {
	t.Helper()
	db, err := database.Open(path)
	require.NoError(t, err)
	defer func() { require.NoError(t, db.Close()) }()
	marked, err := db.Settings().GetValue(t.Context(), database.SettingKeyNewDatabase)
	require.NoError(t, err)
	return marked != ""
}

// Only the run that creates the schema calls a database new. One that is not
// new may hold history, and a wrong mark would let it be deleted.
func TestOnlyACreatedDatabaseIsNew(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "seed.db")
	require.True(t, markedNew(t, path), "created")
	require.True(t, markedNew(t, path), "opened again before the first license check")

	db, err := database.Open(path)
	require.NoError(t, err)
	require.NoError(t, db.Settings().Delete(t.Context(), database.SettingKeyNewDatabase))
	require.NoError(t, db.Close())
	require.False(t, markedNew(t, path), "opened again after it")

	for _, version := range []int64{1, 2, 48, 53} {
		raw := migrateTo(t, version)
		var file string
		require.NoError(t, raw.QueryRow(`SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&file))
		require.NoError(t, raw.Close())
		require.False(t, markedNew(t, file), "updated from schema %d, or created only that far", version)
	}
}
