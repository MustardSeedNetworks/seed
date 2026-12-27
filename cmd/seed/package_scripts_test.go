// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// scriptCommand matches a call of the installed binary in a package script or a
// service definition, outside comments, with its first two arguments.
var scriptCommand = regexp.MustCompile(
	`(?m)^[^#\n]*(?:"\$\{?BINARY\}?"|"?(?:\$\{?INSTALL_DIR\}?|/usr/bin|/usr/local/(?:bin|seed))/seed"?) +([a-z][a-z-]*)(?: +([a-z-]+))?`,
)

// TestPackageScriptsNeedNoHold: an update holds the data while the package
// manager runs these, so a command that takes the same hold would be refused and
// fail the update.
func TestPackageScriptsNeedNoHold(t *testing.T) {
	free := []string{
		"serve", "update", "open", "install-ca", "setup link", "setup reset",
		"interface record-approval", "interface reset", "interface restore-wifi", "interface serve-address",
		"interface check-addresses", "interface revert-address",
	}
	calls := 0
	require.NoError(t, filepath.WalkDir(filepath.Join("..", "..", "deploy"),
		func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			script, err := os.ReadFile(path)
			for _, call := range scriptCommand.FindAllStringSubmatch(string(script), -1) {
				calls++
				if !slices.Contains(free, call[1]) && !slices.Contains(free, call[1]+" "+call[2]) {
					t.Errorf("%s runs %q: if it takes no hold on the data, add it to the list here", path, call[0])
				}
			}
			return err
		}))
	assert.GreaterOrEqual(t, calls, 12, "the pattern no longer finds the calls")
}
