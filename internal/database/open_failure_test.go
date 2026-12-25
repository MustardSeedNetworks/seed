package database_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
)

// These tests pin #4349: a database that does not open is never replaced,
// renamed or deleted, whatever the reason. The files are real, and every
// failure is one SQLite itself reports.

const keptAccount = "kept-account"

// rewindMigrations makes the next open run the migrations from version on
// again. Migration 47 then fails, because the index it drops is already gone;
// migration 46 rebuilds the users table and succeeds.
func rewindMigrations(version string) string {
	return "DELETE FROM goose_db_version WHERE version_id >= " + version
}

func rawOpen(t *testing.T, path string) *sql.DB {
	t.Helper()
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func rawExec(t *testing.T, conn *sql.DB, statements ...string) {
	t.Helper()
	for _, statement := range statements {
		if _, err := conn.ExecContext(t.Context(), statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
}

const insertKeptAccount = `INSERT INTO users (username, password_hash, role, created_at, updated_at)
	VALUES ('` + keptAccount + `', 'hash', 'admin', '2026-12-21T00:00:00Z', '2026-12-21T00:00:00Z')`

// liveDatabase is a closed, checkpointed seed.db holding keptAccount, after
// the given statements.
func liveDatabase(t *testing.T, statements ...string) string {
	t.Helper()
	path := dbtest.Path(t)
	conn := rawOpen(t, path)
	rawExec(t, conn, insertKeptAccount)
	rawExec(t, conn, statements...)
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

// crashedDatabase is what a killed daemon leaves: keptAccount and the
// statements are committed, but only to the write-ahead log.
func crashedDatabase(t *testing.T, statements ...string) string {
	t.Helper()
	running := dbtest.Path(t)
	conn := rawOpen(t, running)
	rawExec(t, conn, "PRAGMA journal_mode=WAL", "PRAGMA wal_autocheckpoint=0", insertKeptAccount)
	rawExec(t, conn, statements...)

	path := filepath.Join(t.TempDir(), "seed.db")
	for _, suffix := range []string{"", "-wal"} {
		writeFile(t, path+suffix, readFile(t, running+suffix))
	}
	if bytes.Contains(readFile(t, path), []byte(keptAccount)) {
		t.Fatal("the row reached the main file; this is not an uncheckpointed commit")
	}
	return path
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// overwritePage fills the root page of a table or index with 0xFF.
func overwritePage(t *testing.T, path, object string) {
	t.Helper()
	conn := rawOpen(t, path)
	var root, size int
	if err := conn.QueryRowContext(t.Context(),
		"SELECT rootpage FROM sqlite_schema WHERE name = ?", object).Scan(&root); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRowContext(t.Context(), "PRAGMA page_size").Scan(&size); err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	data := readFile(t, path)
	copy(data[(root-1)*size:root*size], bytes.Repeat([]byte{0xFF}, size))
	writeFile(t, path, data)
}

// snapshot reads every file in the database's directory but the -shm index,
// which SQLite rebuilds from the log and which holds no data of its own.
func snapshot(t *testing.T, path string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, entry := range entries {
		if entry.IsDir() || strings.HasSuffix(entry.Name(), "-shm") {
			continue
		}
		files[entry.Name()] = string(readFile(t, filepath.Join(filepath.Dir(path), entry.Name())))
	}
	return files
}

func requireUnchanged(t *testing.T, path string, before map[string]string) {
	t.Helper()
	after := snapshot(t, path)
	for name, content := range before {
		got, ok := after[name]
		if !ok {
			t.Errorf("%s is gone", name)
		} else if got != content {
			t.Errorf("%s changed: %d bytes, was %d", name, len(got), len(content))
		}
	}
	for name, content := range after {
		// The copy an upgrade makes first is the one file that may be new.
		copied := strings.Contains(name, ".before-upgrade-") && strings.HasSuffix(name, ".tar.gz")
		if _, ok := before[name]; !ok && content != "" && !copied {
			t.Errorf("%s (%d bytes) appeared", name, len(content))
		}
	}
}

func requireKeptAccount(t *testing.T, path string) {
	t.Helper()
	var count int
	if err := rawOpen(t, path).QueryRowContext(t.Context(),
		"SELECT COUNT(*) FROM users WHERE username = ?", keptAccount).Scan(&count); err != nil {
		t.Fatalf("read the original rows: %v", err)
	}
	if count != 1 {
		t.Errorf("%d rows for %s in %s, want 1", count, keptAccount, path)
	}
}

func openWithoutWaiting(path string) (*database.DB, error) {
	cfg := database.DefaultConfig(path)
	cfg.BusyTimeout = 1
	return database.OpenWithConfig(cfg)
}

// requireOpenError opens path, which must fail with the primary SQLite result
// code want (0 for a failure that is not SQLite's) and a message that names
// the file and the next step.
func requireOpenError(t *testing.T, path string, want int, step string) *database.OpenError {
	t.Helper()
	db, err := openWithoutWaiting(path)
	if err == nil {
		_ = db.Close()
		t.Fatal("the database opened")
	}
	openErr, ok := errors.AsType[*database.OpenError](err)
	if !ok {
		t.Fatalf("error %T (%v) is not an OpenError", err, err)
	}
	code := 0
	if sqliteErr, isSQLite := errors.AsType[*sqlite.Error](err); isSQLite {
		code = sqliteErr.Code() & 0xff
	}
	if code != want {
		t.Errorf("SQLite result code %d, want %d (%v)", code, want, err)
	}
	for _, part := range []string{path, step} {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("message %q does not contain %q", err, part)
		}
	}
	return openErr
}

// cappedName marks the databases whose connections may not grow the file,
// which is how a full disk looks to SQLite: SQLITE_FULL on the next new page.
const cappedName = "capped.db"

// capPages applies that limit. Registering the hook twice is harmless.
func capPages() {
	sqlite.RegisterConnectionHook(func(conn sqlite.ExecQuerierContext, dsn string) error {
		if !strings.Contains(dsn, cappedName+"?") {
			return nil
		}
		// SQLite raises a limit below the current size to the current size.
		_, err := conn.ExecContext(context.Background(), "PRAGMA max_page_count=1", nil)
		return err
	})
}

func TestOpenFailureLeavesTheDatabaseAlone(t *testing.T) {
	t.Run("full disk during a migration", func(t *testing.T) {
		source := liveDatabase(t, rewindMigrations("46"), "VACUUM")
		path := filepath.Join(t.TempDir(), cappedName)
		writeFile(t, path, readFile(t, source))
		before := snapshot(t, path)
		capPages()

		openErr := requireOpenError(t, path, sqlite3.SQLITE_FULL, "Free space")
		if openErr.Corrupt() {
			t.Error("a full disk is reported as corruption")
		}
		requireUnchanged(t, path, before)
		requireKeptAccount(t, path)
	})

	t.Run("failing migration", func(t *testing.T) {
		path := liveDatabase(t, rewindMigrations("47"))
		before := snapshot(t, path)

		openErr := requireOpenError(t, path, sqlite3.SQLITE_ERROR, "previous version")
		if openErr.Corrupt() {
			t.Error("a failed migration is reported as corruption")
		}
		if strings.Contains(openErr.Error(), "seed restore") ||
			!strings.Contains(
				openErr.Error(),
				"The database is unchanged, so you can also install the previous version",
			) {
			t.Errorf("%q does not say that the previous version still opens it", openErr)
		}
		requireUnchanged(t, path, before)
		requireKeptAccount(t, path)
	})

	// SQLite may move the log's commits into the database file here, as at any
	// close, so the rows are what must survive, not the bytes.
	t.Run("failing migration with uncheckpointed commits", func(t *testing.T) {
		path := crashedDatabase(t, rewindMigrations("47"))

		requireOpenError(t, path, sqlite3.SQLITE_ERROR, "previous version")
		requireKeptAccount(t, path)
	})

	t.Run("locked by another process", func(t *testing.T) {
		path := liveDatabase(t, rewindMigrations("46"))
		before := snapshot(t, path)
		other := rawOpen(t, path)
		rawExec(t, other, "BEGIN IMMEDIATE")

		openErr := requireOpenError(t, path, sqlite3.SQLITE_BUSY, "Another process")
		if !openErr.Locked() || openErr.Corrupt() {
			t.Errorf("Locked() = %v, Corrupt() = %v; want true, false", openErr.Locked(), openErr.Corrupt())
		}
		rawExec(t, other, "ROLLBACK")
		if err := other.Close(); err != nil {
			t.Fatal(err)
		}
		requireUnchanged(t, path, before)
		requireKeptAccount(t, path)
	})

	t.Run("no permission", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("needs an account that a file mode stops")
		}
		path := liveDatabase(t)
		before := snapshot(t, path)
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}

		requireOpenError(t, path, sqlite3.SQLITE_CANTOPEN, "account can read and write")
		if err := os.Chmod(path, 0o600); err != nil {
			t.Fatal(err)
		}
		requireUnchanged(t, path, before)
		requireKeptAccount(t, path)
	})
}

func TestAFailedUpdateSaysHowToGoBack(t *testing.T) {
	path := liveDatabase(t, rewindMigrations("46"))
	// The second start finds what the first one left.
	for range 2 {
		openErr := requireOpenError(t, path, sqlite3.SQLITE_ERROR, "previous version")
		way := regexp.MustCompile(
			`\.before-upgrade-\S+\.tar\.gz holds the database .* run 'seed restore' with that copy`,
		)
		if !way.MatchString(openErr.Error()) {
			t.Errorf("%q does not say how to go back", openErr)
		}
	}
	requireKeptAccount(t, path)
}

func TestDamagedDatabaseIsRefusedAndKept(t *testing.T) {
	const step = "seed reset-database"
	tests := []struct {
		name string
		make func(t *testing.T) string
		code int
	}{
		{"not a database", func(t *testing.T) string {
			path := filepath.Join(t.TempDir(), "seed.db")
			writeFile(t, path, bytes.Repeat([]byte("not a database\n"), 1000))
			return path
		}, sqlite3.SQLITE_NOTADB},
		{"not a database, with a log", func(t *testing.T) string {
			path := crashedDatabase(t)
			writeFile(t, path, bytes.Repeat([]byte("not a database\n"), 1000))
			return path
		}, sqlite3.SQLITE_NOTADB},
		{"damaged schema page", func(t *testing.T) string {
			path := liveDatabase(t)
			data := readFile(t, path)
			copy(data[100:], bytes.Repeat([]byte{0xFF}, 400))
			writeFile(t, path, data)
			return path
		}, sqlite3.SQLITE_CORRUPT},
		{"damaged migration history", func(t *testing.T) string {
			path := liveDatabase(t)
			overwritePage(t, path, "goose_db_version")
			return path
		}, sqlite3.SQLITE_CORRUPT},
		{"damaged page read inside a migration", func(t *testing.T) string {
			path := liveDatabase(t, rewindMigrations("46"))
			overwritePage(t, path, "users")
			return path
		}, sqlite3.SQLITE_CORRUPT},
		{"empty file beside a log", func(t *testing.T) string {
			path := crashedDatabase(t)
			writeFile(t, path, nil)
			return path
		}, 0},
		{"log with no database", func(t *testing.T) string {
			path := crashedDatabase(t)
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			return path
		}, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := tc.make(t)
			before := snapshot(t, path)

			if openErr := requireOpenError(t, path, tc.code, step); !openErr.Corrupt() {
				t.Error("damage is not reported as damage")
			}
			requireUnchanged(t, path, before)
		})
	}
}

// A crash with commits still in the log is not damage: the next open reads
// them.
func TestOpenRecoversUncheckpointedCommits(t *testing.T) {
	path := crashedDatabase(t)
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	requireKeptAccount(t, path)
}

func asideTime() time.Time { return time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC) }

const asideSuffix = ".set-aside-20261221T120000Z"

func TestSetAsideKeepsEveryFile(t *testing.T) {
	path := crashedDatabase(t)
	writeFile(t, path+"-shm", []byte("index"))
	want := map[string][]byte{}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		want[suffix] = readFile(t, path+suffix)
	}

	aside, err := database.SetAside(path, asideTime())
	if err != nil {
		t.Fatal(err)
	}
	if aside != path+asideSuffix {
		t.Errorf("set aside to %s, want %s", aside, path+asideSuffix)
	}
	for suffix, content := range want {
		if !bytes.Equal(readFile(t, aside+suffix), content) {
			t.Errorf("%s changed", aside+suffix)
		}
		if _, statErr := os.Lstat(path + suffix); !errors.Is(statErr, os.ErrNotExist) {
			t.Errorf("%s is still there (%v)", path+suffix, statErr)
		}
	}
	if err = os.Remove(aside + "-shm"); err != nil {
		t.Fatal(err)
	}
	requireKeptAccount(t, aside)
}

func TestSetAsideNeverReplacesAnEarlierCopy(t *testing.T) {
	for _, suffix := range []string{"", "-wal"} {
		path := crashedDatabase(t)
		earlier := path + asideSuffix + suffix
		writeFile(t, earlier, []byte("earlier copy"))

		aside, err := database.SetAside(path, asideTime())
		if err != nil || aside != path+asideSuffix+"-2" {
			t.Fatalf("set aside to %s, %v; want %s-2", aside, err, path+asideSuffix)
		}
		if got := readFile(t, earlier); string(got) != "earlier copy" {
			t.Errorf("the earlier copy's %q file holds %q", suffix, got)
		}
		requireKeptAccount(t, aside)
	}
}

// The database's new name is the longest a file may have, so the log's, four
// characters longer, is refused by the filesystem after the database moved.
func TestSetAsidePutsBackWhatItMoved(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("path limits differ there")
	}
	const maxName = 255
	source := crashedDatabase(t)
	path := filepath.Join(t.TempDir(), strings.Repeat("d", maxName-len(asideSuffix)))
	for _, suffix := range []string{"", "-wal"} {
		writeFile(t, path+suffix, readFile(t, source+suffix))
	}
	before := snapshot(t, path)

	if _, err := database.SetAside(path, asideTime()); err == nil {
		t.Fatal("the log's rename did not fail")
	}
	requireUnchanged(t, path, before)
	requireKeptAccount(t, path)
}

func TestSetAsideFailsWithNothingToMove(t *testing.T) {
	_, err := database.SetAside(filepath.Join(t.TempDir(), "seed.db"), asideTime())
	if !errors.Is(err, database.ErrNoDatabase) {
		t.Errorf("error = %v, want ErrNoDatabase", err)
	}
}
