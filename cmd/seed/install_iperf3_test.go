//go:build !windows

package main

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/paths"
)

// TestInstallTakesIperf3Along installs from an unpacked archive over an older Seed whose
// iperf3 is running, and uninstalls again.
func TestInstallTakesIperf3Along(t *testing.T) {
	archive, prefix := t.TempDir(), t.TempDir()
	write := func(path, text string) {
		t.Helper()
		require.NoError(t, os.WriteFile(path, []byte(text), 0o600))
	}
	requireText := func(want string, file io.Reader, err error) {
		t.Helper()
		require.NoError(t, err)
		got, err := io.ReadAll(file)
		require.NoError(t, err)
		require.Equal(t, want, string(got))
	}
	write(filepath.Join(archive, "iperf3"), "new iperf3")
	write(filepath.Join(archive, "iperf3.LICENSE"), "its license")
	seed := filepath.Join(prefix, "bin", "seed")
	program := filepath.Join(prefix, "lib", "seed", "iperf3")
	require.NoError(t, makeProgramDir(seed))
	require.NoError(t, makeProgramDir(program))
	write(program, "old iperf3")
	running, err := os.Open(program)
	require.NoError(t, err)
	t.Cleanup(func() { _ = running.Close() })

	// Without --force the older iperf3 stays, and gets no license of another one.
	require.NoError(t, installIperf3(filepath.Join(archive, "seed"), seed, false))
	installed, err := os.Open(program)
	requireText("old iperf3", installed, err)
	require.NoFileExists(t, program+".LICENSE")

	require.NoError(t, installIperf3(filepath.Join(archive, "seed"), seed, true))
	installed, err = os.Open(program)
	requireText("new iperf3", installed, err)
	requireText("old iperf3", running, nil)
	license, err := os.Open(program + ".LICENSE")
	requireText("its license", license, err)
	for file, mode := range map[string]os.FileMode{program: 0o755, program + ".LICENSE": 0o644} {
		info, statErr := os.Stat(file)
		require.NoError(t, statErr)
		require.Equal(t, mode, info.Mode().Perm(), file)
	}
	entries, err := os.ReadDir(filepath.Join(prefix, "bin"))
	require.NoError(t, err)
	require.Empty(t, entries, "the bin folder gets no iperf3")

	removeBinary(t.Context(), &paths.Paths{BinaryDir: filepath.Dir(seed)}, paths.ModeSystem)
	require.NoDirExists(t, filepath.Dir(program))
}
