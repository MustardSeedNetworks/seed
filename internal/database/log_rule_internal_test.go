package database

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/testutil/accesstest"
)

// SQLite would fill the disk first, and then nothing could be saved.
func TestTheLogIsWrittenBackOnlyWithRoomForIt(t *testing.T) {
	t.Parallel()
	// Refusing to compact leaves the database open until the process ends.
	path := crashedWithLargeLogIn(t, accesstest.LeftOpen(t))
	conn := openRaw(t, path)
	stored, err := fileSize(path)
	require.NoError(t, err)
	grows := scalar[int64](t, conn, "PRAGMA page_count")*scalar[int64](t, conn, "PRAGMA page_size") - stored
	require.Greater(t, grows, int64(megabyte))
	free := uint64(grows) + largeLog
	room := func(string) (uint64, error) { return free, nil }
	require.NoError(t, roomForLog(t.Context(), conn, path, room))
	free -= megabyte
	err = roomForLog(t.Context(), conn, path, room)
	require.ErrorIs(t, err, errNoRoomToWriteBack)
	require.ErrorContains(t, err, "free at least")

	_, err = compactWith(t.Context(), path, room)
	require.ErrorIs(t, err, errNoRoomToWriteBack)
	after, err := fileSize(path)
	require.NoError(t, err)
	require.Equal(t, stored, after, "compacting wrote the log back")
}

// waitingDatabase has a large log that cannot be written back.
func waitingDatabase(t *testing.T) *DB {
	t.Helper()
	path := crashedWithLargeLog(t)
	db := &DB{rule: &logRule{}, path: path}
	db.rule.keep.Store(true)
	dsn := "file:" + sqliteURIPath(path) + "?_pragma=foreign_keys(1)"
	var err error
	db.writeConn, err = db.rule.openHandle(dsn, 1, 1, 0)
	require.NoError(t, err)
	db.readConn, err = db.rule.openHandle(dsn, 1, 1, 0)
	require.NoError(t, err)
	db.reportConn, err = db.rule.openHandle(dsn, 1, 1, 0)
	require.NoError(t, err)
	require.NoError(t, db.writeBackLog("file:/nowhere/seed.db", time.Hour))
	closeFully(t, db)
	require.NotNil(t, db.writeBack)
	db.readConn.SetConnMaxLifetime(time.Millisecond)
	db.reportConn.SetConnMaxLifetime(time.Millisecond)
	return db
}

func TestNothingElseWritesALargeLogBack(t *testing.T) {
	t.Parallel()
	db := waitingDatabase(t)
	stored, err := fileSize(db.path)
	require.NoError(t, err)
	unchanged := func(what string) {
		t.Helper()
		_, err = db.Exec(t.Context(), "INSERT INTO big SELECT zeroblob(10)")
		require.NoError(t, err)
		size, sizeErr := fileSize(db.path)
		require.NoError(t, sizeErr)
		require.Equal(t, stored, size, what)
	}
	unchanged("a save")

	purged, err := db.purgeOlderThan(t.Context(), "big",
		"DELETE FROM big WHERE rowid IN (SELECT rowid FROM big WHERE rowid < ? LIMIT ?)", 5)
	require.NoError(t, err)
	require.Zero(t, purged, "it would only make the log larger")
	unchanged("the clean-up of expired records")

	_, err = db.Exec(t.Context(), `INSERT INTO users
		(username, password_hash, role, totp_enabled, totp_secret, created_at, updated_at)
		VALUES ('a', 'x', 'admin', 1, 'plain', '', '')`)
	require.NoError(t, err)
	names, err := db.ClearTOTPSecrets(t.Context(), func(string) bool { return false })
	require.NoError(t, err)
	require.Len(t, names, 1)
	unchanged("erasing second factors")

	require.Eventually(t, func() bool {
		return db.readConn.Stats().OpenConnections+db.reportConn.Stats().OpenConnections == 0
	}, 10*time.Second, 20*time.Millisecond, "past their lifetime")
	unchanged("replaced connections")

	canceled, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	_, err = db.Exec(canceled, `WITH RECURSIVE c(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM c)
		INSERT INTO big SELECT i FROM c WHERE i < 0`)
	require.Error(t, err)
	unchanged("a canceled statement, after which the connection is replaced")
	require.Zero(t, scalar[int](t, db.writeConn, "PRAGMA wal_autocheckpoint"))

	require.NoError(t, db.Close())
	size, err := fileSize(db.path)
	require.NoError(t, err)
	require.Equal(t, stored, size, "closing")
}

var (
	opensDatabase  = regexp.MustCompile(`sql\.Open(DB)?\(|wal_checkpoint|\b(openHandle|openFile)\(`)
	followsLogRule = regexp.MustCompile(`rule\.openHandle\(|^func (\(.*\) )?(openHandle|openFile)\(|^\s*//`)
)

// A connection opened past logRule, or a checkpoint past DB.checkpoint, can write
// a large log back at the wrong moment. Whoever adds one says here why it cannot.
func TestOnlyKnownPlacesOpenOrWriteBack(t *testing.T) {
	t.Parallel()
	known := map[string]string{
		"access_file.go: openFile(":      "openToChange: Seed is stopped, and a log that was there is kept",
		"access_file.go: sql.Open(":      "openFile itself",
		"access_file.go: wal_checkpoint": "changing.finish, only for a log of its own",
		"access_forward.go: openFile(":   "a new file",
		"access_state.go: openFile(":     "read-only, or a working copy",
		"compact.go: openHandle(":        "Seed is stopped; roomForLog comes first",
		"compact.go: wal_checkpoint":     "as above",
		"database.go: sql.Open(":         "openHandle itself",
		"goose.go: openHandle(":          "migrateDSN keeps the log, and the handles stay open beside it",
		"large_log.go: openHandle(":      "writeBackLog's own",
		"large_log.go: sql.Open(":        "read-only",
		"large_log.go: wal_checkpoint":   "writeBackLog's own, after roomForLog",
		"log_rule.go: sql.Open(":         "never opens the file",
		"log_rule.go: sql.OpenDB(":       "logRule.openHandle itself",
		"log_rule.go: wal_checkpoint":    "DB.checkpoint itself",
		"open_error.go: sql.Open(":       "read-only",
		"schema_mark.go: openFile(":      "read-only",
		"upgrade_copy.go: openHandle(":   "a new file",
	}
	found := map[string]bool{}
	require.NoError(t, filepath.WalkDir("../..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && (entry.Name() == "node_modules" || entry.Name() == ".git") {
			return fs.SkipDir
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		source, err := os.ReadFile(path)
		for _, what := range opensOrWritesBack(string(source)) {
			found[filepath.Base(path)+": "+what] = true
		}
		return err
	}))
	for where := range found {
		require.Contains(t, known, where)
	}
	for where := range known {
		require.Contains(t, found, where, "it is gone, so remove the entry")
	}
}

func opensOrWritesBack(source string) []string {
	var found []string
	for line := range strings.Lines(source) {
		code, _, _ := strings.Cut(line, " //")
		if !followsLogRule.MatchString(code) {
			found = append(found, opensDatabase.FindAllString(code, -1)...)
		}
	}
	return found
}
