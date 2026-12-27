package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The clock stands still in each of these tests: only a sleep would move it.

func TestTwoArchivesInTheSameSecond(t *testing.T) {
	for _, command := range []string{"backup", "support-bundle"} {
		t.Run(command, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				in := newOpsInstall(t, nil)
				t.Chdir(t.TempDir())
				for range 3 {
					code, _, stderr := in.run(command)
					require.Zero(t, code, stderr)
				}
				found, err := filepath.Glob("seed-*")
				require.NoError(t, err)
				require.Len(t, found, 3)
				assert.True(t, strings.HasSuffix(found[0], "Z-2.tar.gz"), found[0])
				assert.True(t, strings.HasSuffix(found[1], "Z-3.tar.gz"), found[1])
				assert.True(t, strings.HasSuffix(found[2], "Z.tar.gz"), found[2])
				first := accessForTest(t, found[2])
				assert.Contains(t, first, privateAccess)
				assert.Equal(t, first, accessForTest(t, found[0]), "the second archive is as private as the first")
				assert.Equal(t, first, accessForTest(t, found[1]))

				_, _, stderr := in.run(command, "-o", found[2])
				assert.Contains(t, stderr, "create "+found[2], "a name the operator gives is refused when it is taken")
			})
		})
	}
}

func TestTwoRestoresInTheSameSecond(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		in, archive := backedUp(t, nil)
		stem := filepath.Join(restoreWorkDir(layout{DBPath: in.dbPath}, archive),
			strings.TrimSuffix(filepath.Base(archive), archiveSuffix)+".pre-restore-")
		var kept []string
		for range 2 {
			code, stdout, stderr := in.run("restore", "--yes", archive)
			require.Zero(t, code, stderr)
			_, after, _ := strings.Cut(stdout, "Kept the previous state in ")
			name, _, _ := strings.Cut(after, ". It holds")
			kept = append(kept, name)
		}
		assert.Equal(t, strings.TrimSuffix(kept[0], archiveSuffix)+"-2"+archiveSuffix, kept[1])
		assert.True(t, strings.HasPrefix(kept[0], stem), kept[0])

		// The second copy is a backup like any other.
		code, _, stderr := in.run("restore", "--yes", kept[1])
		require.Zero(t, code, stderr)
		_, err := os.Stat(kept[0])
		assert.NoError(t, err)
	})
}
