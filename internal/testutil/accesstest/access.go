// Package accesstest takes access to a file or directory away from the test that owns
// it, or gives it to everybody, on every system: with the mode on Unix and with the
// access list on Windows.
package accesstest

import (
	"os"
	"testing"
)

// Nobody lets no account open path. What it returns gives the access back, and the end of
// the test does so too.
func Nobody(tb testing.TB, path string) func() {
	tb.Helper()
	return set(tb, path, nobody)
}

// ReadOnly lets nobody change what is in the directory dir, until then.
func ReadOnly(tb testing.TB, dir string) func() {
	tb.Helper()
	return set(tb, dir, readOnly)
}

// Everybody lets every account change what is in the directory dir, until then.
func Everybody(tb testing.TB, dir string) func() {
	tb.Helper()
	return set(tb, dir, everybody)
}

const asUserEnv = "SEED_TESTS_AS_USER"

// AsUser runs what a test at the top level checks, with nothing else in it, without the
// rights of an administrator. On Windows, where the tests have them, that is in a second
// process.
func AsUser(t *testing.T, run func()) {
	t.Helper()
	asUser(t, run)
}

// IsUser reports whether this is that second process.
func IsUser() bool { return os.Getenv(asUserEnv) != "" }
