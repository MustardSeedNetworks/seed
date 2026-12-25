// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestArchivesIn(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"seed.db", "bundle.zip", "mine.TAR.GZ", "old.tar.gz"} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), nil, 0o600))
	}
	require.NoError(t, os.Mkdir(filepath.Join(dir, "folder.tar.gz"), 0o700))
	names, err := archivesIn(dir)
	require.NoError(t, err)
	assert.Equal(t, []string{"mine.TAR.GZ", "old.tar.gz"}, names)
	names, err = archivesIn(filepath.Join(dir, "missing"))
	require.NoError(t, err)
	assert.Empty(t, names)
}
