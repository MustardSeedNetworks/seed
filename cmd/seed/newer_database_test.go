package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database"
)

// changedByALaterSeed is what a later version leaves that this one cannot use.
const changedByALaterSeed = `INSERT INTO goose_db_version (version_id, is_applied) VALUES (99999, 1);
	PRAGMA user_version = 99999;
	ALTER TABLE logs RENAME TO logs_of_a_later_version;
	UPDATE users SET is_active = 0 WHERE username = 'bob'`

func TestALaterVersionsDatabaseIsLeftAlone(t *testing.T) {
	in, archive := backedUp(t, nil)
	in.exec(changedByALaterSeed)
	before, _ := in.read(in.dbPath)

	_, err := database.Open(in.dbPath)
	require.Equal(t, exitNeedsOperator, exitCodeFor(databaseStartError(err)))
	for _, command := range [][]string{{"backup", "-o", filepath.Join(t.TempDir(), "b.tar.gz")}, {"compact-database"}} {
		code, _, stderr := in.run(command...)
		require.NotZero(t, code, command)
		require.Contains(t, stderr, "a later version of Seed changed it", command)
		require.Contains(t, stderr, "Install the later version again", command)
	}
	after, _ := in.read(in.dbPath)
	require.Equal(t, before, after)

	// The way back: a restore replaces it, and still sees who was shut out since.
	code, _, stderr := in.run("restore", "--yes", archive)
	require.Zero(t, code, stderr)
	assert.Equal(t, "ann:hash-ann:true bob:hash-bob:false", in.accounts())
	assert.NoError(t, database.RefuseNewer(t.Context(), in.dbPath))
}

func TestRestoreRefusesALaterVersionsBackup(t *testing.T) {
	in, _ := backedUp(t, nil)
	mine, _ := in.read(in.dbPath)
	archive := filepath.Join(t.TempDir(), "later.tar.gz")
	later, _ := backedUp(t, nil)
	later.exec(changedByALaterSeed)
	l := layout{ConfigPath: later.configPath, DBPath: later.dbPath, CertFile: later.certFile, KeyFile: later.keyFile}
	file, err := createOperatorFile(archive, "")
	require.NoError(t, err)
	_, err = writeBackup(l, file, time.Now())
	require.NoError(t, file.finish(err))

	code, _, stderr := in.run("restore", "--yes", "--paths", "machine", archive)
	require.NotZero(t, code)
	require.Contains(t, stderr, "a later version of Seed changed it")
	require.Contains(t, stderr, "Install the version that made the backup")
	kept, _ := in.read(in.dbPath)
	require.Equal(t, mine, kept)
}
