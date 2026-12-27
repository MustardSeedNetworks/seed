// Package tmpdir gives tests the temporary directories that Windows needs to be
// different from what [testing.T.TempDir] returns.
package tmpdir

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"

	"github.com/MustardSeedNetworks/seed/internal/paths"
)

// AsUserEnv is set in a second process that runs one test without the rights of an
// administrator, so it can neither need nor make the directories of RunAdminOnly.
const AsUserEnv = "SEED_TESTS_AS_USER"

// RunAdminOnly is [testing.M.Run] for a TestMain whose tests need directories
// that only administrators can change, as Seed's own are. On Windows the user's
// own temporary directory gives that user access, so everything that verifies a
// path refuses it. There the tests get one below ProgramData, unless only
// administrators can change the temporary directory, and like Seed's main they
// give what they create to Administrators, so they need an elevated shell.
func RunAdminOnly(m *testing.M) int {
	if runtime.GOOS != "windows" || os.Getenv(AsUserEnv) != "" {
		return m.Run()
	}
	name := fmt.Sprintf("seed-tests-%d", os.Getpid())
	dir := filepath.Join(os.TempDir(), name)
	err := prepare(dir)
	if err != nil {
		_ = os.RemoveAll(dir)
		dir = filepath.Join(filepath.Dir(paths.Resolve(paths.ModeSystem).Root), name)
		err = prepare(dir)
	}
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "%s: %v (these tests need an elevated shell)\n", dir, err)
		return 1
	}
	defer func() { _ = os.RemoveAll(dir) }()
	return m.Run()
}

func prepare(dir string) error {
	if err := securedir.OwnFilesAsAdministrators(); err != nil {
		return err
	}
	if err := securedir.Ensure(dir, securedir.Options{}); err != nil {
		return err
	}
	return os.Setenv("TMP", dir)
}

// LeftOpen is a directory for a test that cannot close a file it opens there.
// Windows does not delete an open file, and TempDir fails the test for that, so
// there the directory stays.
func LeftOpen(tb testing.TB) string {
	tb.Helper()
	if runtime.GOOS != "windows" {
		return tb.TempDir()
	}
	dir, err := undeleted()
	if err != nil {
		tb.Fatal(err)
	}
	return dir
}

func undeleted() (string, error) { return os.MkdirTemp("", "seed-test-left-open-") }
