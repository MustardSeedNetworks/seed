package database_test

// migration_crash_test.go pins seed#4385. Eight migrations used to commit
// before goose recorded their version, so a process that died between the two
// ran them again at the next start, on a schema they had already changed. Every
// migration now commits together with its version.

import (
	"database/sql/driver"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
	"modernc.org/sqlite"

	"github.com/MustardSeedNetworks/seed/internal/database"
)

const (
	crashPathEnv = "SEED_TEST_MIGRATION_CRASH_PATH"
	crashStatus  = 42
)

func TestMigrationsLeaveTheTransactionToGoose(t *testing.T) {
	t.Parallel()
	own := regexp.MustCompile(`(?mi)^(-- \+goose NO TRANSACTION|PRAGMA\b.*|(BEGIN|COMMIT|END)\b[^;\n]*;)$`)
	// SQLite writes the mark in the transaction it is set in.
	mark := regexp.MustCompile(`(?m)^PRAGMA user_version = \d+;$`)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, file := range files {
		data, readErr := os.ReadFile(file)
		require.NoError(t, readErr)
		require.Empty(t, own.Find(mark.ReplaceAll(data, nil)), "%s: see migrate in goose.go", file)
	}
}

// TestMigrationSurvivesDyingBeforeItsVersionIsRecorded ends a real process
// after a migration's last statement and before its version is recorded, then
// starts the database again.
func TestMigrationSurvivesDyingBeforeItsVersionIsRecorded(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("starts a process per migration; -short skips it")
	}
	for _, version := range []int64{10, 11, 29, 30, 34, 37, 45, 46} {
		t.Run(strconv.FormatInt(version, 10), func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "seed.db")
			conn := rawOpen(t, path)
			upTo(t, conn, version-1)
			rawExec(t, conn, insertKeptAccount,
				`INSERT INTO api_tokens (id, owner_username, name, token_hash, prefix, scope, created_at)
				 VALUES ('kept-token', '`+keptAccount+`', 'ci', 'aa', 'seed_ci', 'admin', '2026-12-21T00:00:00Z')`,
				`CREATE TRIGGER die_at_record BEFORE INSERT ON goose_db_version
				 WHEN NEW.version_id = `+strconv.FormatInt(version, 10)+`
				 BEGIN SELECT test_die(); END`)
			require.NoError(t, conn.Close())

			child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestMigrationCrashChild$")
			child.Env = append(os.Environ(), crashPathEnv+"="+path)
			out, err := child.CombinedOutput()
			exit, ok := errors.AsType[*exec.ExitError](err)
			require.True(t, ok && exit.ExitCode() == crashStatus, "child ended with %v:\n%s", err, out)

			conn = rawOpen(t, path)
			rawExec(t, conn, `DROP TRIGGER die_at_record`)
			require.NoError(t, conn.Close())

			requireMigratedWithKeptAccount(t, path)
		})
	}
}

func requireMigratedWithKeptAccount(t *testing.T, path string) {
	t.Helper()
	db, err := database.Open(path)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	status, err := db.MigrationStatus(t.Context())
	require.NoError(t, err)
	require.False(t, slices.ContainsFunc(status, func(m database.MigrationInfo) bool { return !m.Applied }))
	require.Equal(t, []string{keptAccount}, queryStrings(t, db.WriteConn(), `SELECT username FROM users`))
	require.Equal(t, []string{"kept-token"}, queryStrings(t, db.WriteConn(), `SELECT id FROM api_tokens`))
	require.Empty(t, queryStrings(t, db.WriteConn(), `SELECT "table" FROM pragma_foreign_key_check`))
}

// TestMigrationCrashChild is the process that dies: test_die exits inside
// goose's insert, with nothing closed or rolled back.
func TestMigrationCrashChild(t *testing.T) {
	path := os.Getenv(crashPathEnv)
	if path == "" {
		t.Skip("run by TestMigrationSurvivesDyingBeforeItsVersionIsRecorded")
	}
	sqlite.MustRegisterScalarFunction("test_die", 0,
		func(*sqlite.FunctionContext, []driver.Value) (driver.Value, error) {
			os.Exit(crashStatus)
			return nil, errors.New("still running")
		})
	db, err := database.Open(path)
	if err == nil {
		_ = db.Close()
	}
	t.Fatalf("the migrations finished: %v", err)
}
