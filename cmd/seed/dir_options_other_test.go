//go:build !windows

package main

import (
	"os"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"
)

// testDirOptions is empty off Windows, where securedir already trusts the
// effective user.
func testDirOptions(testing.TB) securedir.Options { return securedir.Options{} }

const privateAccess = "-rw-------"

// accessForTest is the mode of path.
func accessForTest(tb testing.TB, path string) string {
	tb.Helper()
	info, err := os.Stat(path)
	if err != nil {
		tb.Fatal(err)
	}
	return info.Mode().String()
}
