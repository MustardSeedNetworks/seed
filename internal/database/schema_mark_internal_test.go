package database

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

// Every migration says which Seed may open the database after it, with one of
//
//	-- older Seed works: <release, and what was tried with it on the migrated database>
//	PRAGMA user_version = <the schema of that release>;
//
//	-- older Seed refused: <what it could not do>
//	PRAGMA user_version = <the migration's own number>;
//
// "Works" is what somebody saw, not what the SQL looks like: start the release
// that has the schema named on a database this migration has changed, and use what
// touches the changed tables. Adding a table or a column is mostly harmless;
// renaming, dropping or giving stored values a new meaning is not. A number
// lower than that of an earlier migration would let a Seed in that the earlier
// one shut out, and so is refused too. No other test can tell which of the two
// is true.

// lastUnmarkedMigration is the last one released before the rule.
const lastUnmarkedMigration = 56

var (
	setsMark   = regexp.MustCompile(`(?im)^\s*PRAGMA\s+user_version\s*=\s*(\d+)\s*;\s*$`)
	namesMark  = regexp.MustCompile(`(?i)user_version`)
	saysWorks  = regexp.MustCompile(`(?m)^-- older Seed works: \d+\.\d+\.\d+, \S.*$`)
	saysBreaks = regexp.MustCompile(`(?m)^-- older Seed refused: \S.*$`)
)

// markFault says what is wrong with what a migration declares, or "". least is the
// mark of the migrations before it.
func markFault(migration string, version, least int64) (int64, string) {
	up, _, _ := strings.Cut(migration, "-- +goose Down")
	set := setsMark.FindAllStringSubmatch(up, -1)
	if len(set) != 1 || len(namesMark.FindAllString(up, -1)) != 1 {
		return least, "sets PRAGMA user_version not exactly once"
	}
	mark, err := strconv.ParseInt(set[0][1], 10, 64)
	works, breaks := saysWorks.MatchString(up), saysBreaks.MatchString(up)
	switch {
	case err != nil:
		return least, err.Error()
	case strings.Contains(up, "NO TRANSACTION"):
		return least, "runs outside a transaction, so the mark could be missing"
	case mark < least || mark > version:
		return least, fmt.Sprintf("sets %d, which is not between %d and %d", mark, least, version)
	case mark < version && (!works || breaks):
		return least, "lets an older Seed in without a line that says what was tried"
	case mark == version && (!breaks || works):
		return least, "shuts older Seeds out without a line that says why"
	}
	return mark, ""
}

func TestMigrationsSayWhichSeedMayOpenTheDatabase(t *testing.T) {
	t.Parallel()
	names, err := fs.Glob(migrationsFS, "migrations/*.sql")
	require.NoError(t, err)
	least := int64(lastUnmarkedMigration)
	for _, name := range names {
		version, numErr := goose.NumericComponent(name)
		require.NoError(t, numErr)
		if version <= lastUnmarkedMigration {
			continue
		}
		data, readErr := fs.ReadFile(migrationsFS, name)
		require.NoError(t, readErr)
		var fault string
		least, fault = markFault(string(data), version, least)
		require.Empty(t, fault, "%s; the rule is in schema_mark_internal_test.go", name)
	}
}

func TestMarkFault(t *testing.T) {
	t.Parallel()
	const works, breaks = "-- older Seed works: 0.309.0, started and polled\n", "-- older Seed refused: no such column\n"
	for name, tc := range map[string]struct {
		up   string
		mark int64 // 0 for a fault
	}{
		"harmless":                 {works + "PRAGMA user_version = 57;", 57},
		"breaking":                 {breaks + "PRAGMA user_version = 60;", 60},
		"nothing":                  {"SELECT 1;", 0},
		"no reason":                {"PRAGMA user_version = 57;", 0},
		"works without a release":  {"-- older Seed works: it only adds a table\nPRAGMA user_version = 57;", 0},
		"works, nothing tried":     {"-- older Seed works: 0.309.0\nPRAGMA user_version = 57;", 0},
		"works, but shut out":      {works + "PRAGMA user_version = 60;", 0},
		"refused, but let in":      {breaks + "PRAGMA user_version = 57;", 0},
		"both":                     {works + breaks + "PRAGMA user_version = 57;", 0},
		"lets in one shut out":     {works + "PRAGMA user_version = 56;", 0},
		"a schema still to come":   {breaks + "PRAGMA user_version = 61;", 0},
		"twice":                    {works + "PRAGMA user_version = 57;\nPRAGMA user_version = 58;", 0},
		"in a comment":             {works + "-- PRAGMA user_version = 57;", 0},
		"only on the way down":     {works + "-- +goose Down\nPRAGMA user_version = 57;", 0},
		"outside of a transaction": {"-- +goose NO TRANSACTION\n" + works + "PRAGMA user_version = 57;", 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			mark, fault := markFault("-- +goose Up\n"+tc.up, 60, 57)
			require.Equal(t, tc.mark == 0, fault != "", fault)
			if tc.mark != 0 {
				require.Equal(t, tc.mark, mark)
			}
		})
	}
}

// changedByLater is a database that a version with later migrations changed.
// mark 0 leaves it without one.
func changedByLater(t *testing.T, mark int64) (string, int64) {
	t.Helper()
	known, err := newestSchema()
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "seed.db")
	db, err := Open(path)
	require.NoError(t, err)
	require.NoError(t, db.Close())
	conn := openRaw(t, path)
	for _, stmt := range []string{
		"CREATE TABLE of_a_later_version (a TEXT) STRICT",
		fmt.Sprintf("INSERT INTO goose_db_version (version_id, is_applied) VALUES (%d, 1)", known+1),
		fmt.Sprintf("PRAGMA user_version = %d", mark),
	} {
		_, err = conn.ExecContext(t.Context(), stmt)
		require.NoError(t, err)
	}
	require.NoError(t, conn.Close())
	return path, known
}

func TestADatabaseFromALaterVersion(t *testing.T) {
	t.Parallel()
	known, err := newestSchema()
	require.NoError(t, err)
	for name, tc := range map[string]struct {
		mark  int64
		opens bool
	}{
		"this version works on it": {known, true},
		"an earlier one does too":  {known - 1, true},
		"this version does not":    {known + 1, false},
		"it does not say":          {0, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path, _ := changedByLater(t, tc.mark)
			before, readErr := os.ReadFile(path)
			require.NoError(t, readErr)
			db, openErr := Open(path)
			if tc.opens {
				require.NoError(t, openErr)
				require.NoError(t, RefuseNewer(t.Context(), path))
				version, versionErr := db.SchemaVersion(t.Context())
				require.NoError(t, versionErr)
				require.EqualValues(t, known+1, version, "the later version's work is kept")
				require.NoError(t, db.Close())
				require.Empty(t, copies(t, path))
				return
			}
			for what, refused := range map[string]error{"open": openErr, "backup": RefuseNewer(t.Context(), path)} {
				var newer *NewerSchemaError
				require.ErrorAs(t, refused, &newer, what)
				require.ErrorContains(t, refused, "Install the later version again")
				require.ErrorContains(t, refused, "a backup that this version or an earlier one made")
			}
			_, keepErr := KeepAccess(t.Context(), path, nil, KeepAccessOptions{NoCurrent: true, Actor: "test"})
			var newer *NewerSchemaError
			require.ErrorAs(t, keepErr, &newer, "restore")
			after, readErr := os.ReadFile(path)
			require.NoError(t, readErr)
			require.Equal(t, before, after, "the database was written to")
			require.Empty(t, copies(t, path))
		})
	}
}

// A backup takes every file beside the database, and one run as root would leave
// Seed files it cannot open.
func TestTheCheckLeavesNothingBeside(t *testing.T) {
	t.Parallel()
	known, err := newestSchema()
	require.NoError(t, err)
	for name, logged := range map[string]bool{"without a log": false, "with a log": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path, _ := changedByLater(t, known)
			if logged {
				path = crashedByLater(t)
			}
			before := filesIn(t, filepath.Dir(path))
			refused := RefuseNewer(t.Context(), path)
			require.Equal(t, before, filesIn(t, filepath.Dir(path)))
			var newer *NewerSchemaError
			require.Equal(t, logged, errors.As(refused, &newer), "%v", refused)
		})
	}
}

// crashedByLater is a database whose log alone has the mark that shuts this version
// out, as after a crash.
func crashedByLater(t *testing.T) string {
	t.Helper()
	known, err := newestSchema()
	require.NoError(t, err)
	path, _ := changedByLater(t, known)
	live := openRaw(t, path)
	for _, stmt := range []string{
		"PRAGMA journal_mode = WAL", "PRAGMA wal_autocheckpoint = 0",
		fmt.Sprintf("PRAGMA user_version = %d", known+1),
	} {
		_, err = live.ExecContext(t.Context(), stmt)
		require.NoError(t, err)
	}
	crashed := filepath.Join(t.TempDir(), "seed.db")
	for _, suffix := range []string{"", walSuffix} {
		data, readErr := os.ReadFile(path + suffix)
		require.NoError(t, readErr)
		require.NoError(t, os.WriteFile(crashed+suffix, data, 0o600))
	}
	return crashed
}

func TestARefusedStartChangesNoFile(t *testing.T) {
	t.Parallel()
	known, err := newestSchema()
	require.NoError(t, err)
	for name, database := range map[string]func() string{
		"with a log":    func() string { return crashedByLater(t) },
		"without a log": func() string { path, _ := changedByLater(t, known+1); return path },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path := database()
			before := filesIn(t, filepath.Dir(path))
			_, openErr := Open(path)
			var newer *NewerSchemaError
			require.ErrorAs(t, openErr, &newer)
			require.Equal(t, before, filesIn(t, filepath.Dir(path)))
		})
	}
}

// filesIn is every file in dir by name, with its mode, size and a sum of its content.
func filesIn(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	files := map[string]string{}
	for _, entry := range entries {
		data, readErr := os.ReadFile(filepath.Join(dir, entry.Name()))
		require.NoError(t, readErr)
		info, infoErr := entry.Info()
		require.NoError(t, infoErr)
		files[entry.Name()] = fmt.Sprintf("%v %d %x", info.Mode(), info.Size(), sha256.Sum256(data))
	}
	return files
}

// The message names the copy that this version can use, and no other.
func TestARefusalNamesTheCopy(t *testing.T) {
	t.Parallel()
	path, known := changedByLater(t, 0)
	unusable := fmt.Sprintf("%s.before-upgrade-%d-to-%d-20261225T000000Z.tar.gz", path, known+1, known+2)
	require.NoError(t, os.WriteFile(unusable, nil, 0o600))
	require.NotContains(t, RefuseNewer(t.Context(), path).Error(), unusable)

	usable := fmt.Sprintf("%s.before-upgrade-%d-to-%d-20261224T000000Z.tar.gz", path, known, known+1)
	require.NoError(t, os.WriteFile(usable, nil, 0o600))
	said := RefuseNewer(t.Context(), path).Error()
	require.Contains(t, said, usable)
	require.Contains(t, said, "no raw measurements, and nothing stored since")
}

// A backup can bring back a database that is older than the copy beside it. That
// copy is then no way back for this one.
func TestACopyOfAReplacedDatabaseIsNotKept(t *testing.T) {
	t.Parallel()
	path := previousDatabase(t)
	conn := openRaw(t, path)
	provider, err := gooseProvider(conn)
	require.NoError(t, err)
	_, err = provider.UpTo(t.Context(), previousSchema+1)
	require.NoError(t, err)
	_, err = conn.ExecContext(t.Context(), "UPDATE goose_db_version SET tstamp = datetime('now', '-2 hours')")
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	other := fmt.Sprintf("%s.before-upgrade-%d-to-48-%s.tar.gz",
		path, previousSchema, time.Now().Add(-time.Hour).UTC().Format(upgradeCopyTime))
	require.NoError(t, os.WriteFile(other, nil, 0o600))

	db, err := Open(path)
	require.NoError(t, err)
	require.NoError(t, db.Close())
	made := copies(t, path)
	require.Len(t, made, 1)
	require.NotEqual(t, other, made[0])
	require.Equal(
		t,
		1,
		scalar[int](t, openRaw(t, restoreCopy(t, made[0])), "SELECT count(*) FROM users WHERE username = 'keeper'"),
	)
}

// Several copies can be left. By name, 9 comes after 10, and the older of two
// copies of one schema comes first; of two made in one second, -2 comes before
// the one without a number, and -10 before -2.
func TestARefusalNamesTheNewestCopy(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "seed.db")
	for _, name := range []string{
		"9-to-10-20261224T000000Z", "10-to-12-20261220T000000Z", "10-to-11-20261222T000000Z",
		"10-to-11-20261222T000000Z-2", "10-to-11-20261222T000000Z-10",
		"10-to-13-20261221T000000Z", "11-to-12-20261225T000000Z",
	} {
		require.NoError(t, os.WriteFile(path+".before-upgrade-"+name+".tar.gz", nil, 0o600))
	}
	said := (&NewerSchemaError{schema: 12, known: 10}).wayBack(path)
	require.Contains(t, said, "'seed restore' with "+path+".before-upgrade-10-to-11-20261222T000000Z-10.tar.gz.")
	require.NotContains(t, said, "20261224", "an older schema, though made later")
	require.NotContains(t, said, "20261225", "too new for this version")
}

// The service's working directory is not the one its administrator types in.
func TestARefusalNamesTheWholePath(t *testing.T) {
	path, known := changedByLater(t, 0)
	archive := fmt.Sprintf("%s.before-upgrade-%d-to-%d-20261224T000000Z.tar.gz", path, known, known+1)
	require.NoError(t, os.WriteFile(archive, nil, 0o600))
	t.Chdir(filepath.Dir(path))
	here, err := os.Getwd()
	require.NoError(t, err)
	require.ErrorContains(t, RefuseNewer(t.Context(), filepath.Base(path)), filepath.Join(here, filepath.Base(archive)))
}

// The mark is there if, and only if, the migration is.
func TestAMigrationAndItsMarkGoTogether(t *testing.T) {
	t.Parallel()
	conn := openRaw(t, filepath.Join(t.TempDir(), "seed.db"))
	provider, err := goose.NewProvider(goose.DialectSQLite3, conn, fstest.MapFS{
		"00001_a.sql": {Data: []byte("-- +goose Up\nCREATE TABLE a (a TEXT);\nPRAGMA user_version = 1;")},
		"00002_b.sql": {Data: []byte("-- +goose Up\nPRAGMA user_version = 2;\nCREATE TABLE a (a TEXT);")},
	})
	require.NoError(t, err)
	_, err = provider.Up(t.Context())
	require.ErrorContains(t, err, "already exists")
	require.Equal(t, 1, scalar[int](t, conn, "SELECT MAX(version_id) FROM goose_db_version"))
	require.Equal(t, 1, scalar[int](t, conn, "PRAGMA user_version"))
}

// A copy of a database says who may open it, as the database does.
func TestTheCopyKeepsTheMark(t *testing.T) {
	t.Parallel()
	path := previousDatabase(t)
	conn := openRaw(t, path)
	_, err := conn.ExecContext(t.Context(), "PRAGMA user_version = 44")
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	archive, err := newUpgradeCopier(path).copyBefore(t.Context(), previousSchema, 48)
	require.NoError(t, err)
	require.Equal(t, 44, scalar[int](t, openRaw(t, restoreCopy(t, archive)), "PRAGMA user_version"))
}

// An upgrade that was cut off goes on with its copy, unless an older Seed has run
// on the database since. Whether the database carries a mark does not matter: up
// to 0.308.0 none did, and those versions started on any database.
func TestTheCopyAfterGoingBackWithAndWithoutAMark(t *testing.T) {
	t.Parallel()
	const halfway = previousSchema + 1
	for name, tc := range map[string]struct {
		mark int
		ran  bool
	}{
		"no mark, cut off":                        {0, false},
		"no mark, an older Seed ran":              {0, true},
		"older versions let in, cut off":          {previousSchema, false},
		"older versions let in, an older one ran": {previousSchema, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path := previousDatabase(t)
			copier := newUpgradeCopier(path)
			copier.now = time.Now().Add(-time.Hour)
			first, err := copier.copyBefore(t.Context(), previousSchema, 48)
			require.NoError(t, err)
			conn := openRaw(t, path)
			provider, err := gooseProvider(conn)
			require.NoError(t, err)
			_, err = provider.UpTo(t.Context(), halfway)
			require.NoError(t, err)
			statements := []string{
				fmt.Sprintf("PRAGMA user_version = %d", tc.mark),
				"UPDATE goose_db_version SET tstamp = datetime('now', '-1 hour')",
			}
			if tc.ran {
				// Every start writes the MIB names again.
				statements = append(
					statements,
					`INSERT INTO mib_oid_names (name, oid) VALUES ('sysDescr', '1.3.6.1.2.1.1.1')`,
					`INSERT INTO users (username, password_hash, role, created_at, updated_at)
					 VALUES ('since', 'hash', 'admin', 't1', 't1')`,
				)
			}
			for _, stmt := range statements {
				_, err = conn.ExecContext(t.Context(), stmt)
				require.NoError(t, err, stmt)
			}
			require.NoError(t, conn.Close())

			db, err := Open(path)
			require.NoError(t, err)
			require.NoError(t, db.Close())
			made := copies(t, path)
			require.Len(t, made, 1)
			require.Equal(t, !tc.ran, made[0] == first, made[0])
			copied := openRaw(t, restoreCopy(t, made[0]))
			require.Equal(t, tc.ran, scalar[bool](t, copied, "SELECT count(*) FROM users WHERE username = 'since'"))
			if tc.ran {
				require.Equal(t, tc.mark, scalar[int](t, copied, "PRAGMA user_version"))
			}
		})
	}
}
