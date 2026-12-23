// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/setupcode"
	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

// TestNothingOpensAMixedDataDirectory: an update was cut off while it replaced
// the data, and the database is not there yet. No command may take that for a
// new install, or keep or change what is there.
func TestNothingOpensAMixedDataDirectory(t *testing.T) {
	in := newOpsInstall(t, nil)
	in.plantDatabase("ann")
	dataDir := filepath.Dir(in.dbPath)
	require.NoError(t, os.Remove(in.dbPath))
	in.writeFile(filepath.Join(dataDir, update.MixedName), "{}")
	names := func() []string {
		t.Helper()
		entries, err := os.ReadDir(dataDir)
		require.NoError(t, err)
		list := make([]string, 0, len(entries))
		for _, e := range entries {
			list = append(list, e.Name())
		}
		return list
	}
	before := names()

	archive := filepath.Join(t.TempDir(), "backup.tar.gz")
	for name, args := range map[string][]string{
		"backup":           {"backup", "-o", archive},
		"restore":          {"restore", "--yes", archive},
		"compact-database": {"compact-database"},
		"reset-database":   {"reset-database", "--force"},
	} {
		code, _, stderr := in.run(args...)
		assert.NotZero(t, code, name)
		assert.Contains(t, stderr, "sudo seed update", name)
	}
	assert.NoFileExists(t, archive)

	_, err := setupHeadless(t.Context(), in.configPath, in.dbPath, "admin", true, setupcode.UpdatesOff, nil)
	require.ErrorIs(t, err, update.ErrStateMixed)

	cfg := config.DefaultConfig()
	cfg.Database.Path = in.dbPath
	_, err = initializeDatabase(cfg)
	require.ErrorIs(t, err, update.ErrStateMixed)
	assert.Equal(t, exitNeedsOperator, exitCodeFor(err))
	assert.Equal(t, before, names(), "something was written")
}
