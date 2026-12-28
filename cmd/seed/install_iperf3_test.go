//go:build !windows

package main

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/paths"
)

// TestInstallTakesIperf3Along installs from an unpacked archive over an older Seed whose
// iperf3 is running, and uninstalls again.
func TestInstallTakesIperf3Along(t *testing.T) {
	archive, prefix := t.TempDir(), t.TempDir()
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(archive, "iperf3"), "new iperf3")
	write(filepath.Join(archive, "iperf3.LICENSE"), "its license")
	seed := filepath.Join(prefix, "bin", "seed")
	program := filepath.Join(prefix, "lib", "seed", "iperf3")
	for _, file := range []string{seed, program} {
		if err := makeProgramDir(file); err != nil {
			t.Fatal(err)
		}
	}
	write(program, "old iperf3")
	running, err := os.Open(program)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = running.Close() })

	install := func(force bool, want string) {
		t.Helper()
		if installErr := installIperf3(filepath.Join(archive, "seed"), seed, force); installErr != nil {
			t.Fatal(installErr)
		}
		if got, readErr := os.ReadFile(program); readErr != nil || string(got) != want {
			t.Errorf("force %v: the installed iperf3 is %q (%v), want %q", force, got, readErr, want)
		}
	}
	install(false, "old iperf3")
	install(true, "new iperf3")
	if old, readErr := io.ReadAll(running); readErr != nil || string(old) != "old iperf3" {
		t.Errorf("the running iperf3 became %q (%v)", old, readErr)
	}
	if license, readErr := os.ReadFile(program + ".LICENSE"); readErr != nil || string(license) != "its license" {
		t.Errorf("the license beside iperf3 is %q (%v)", license, readErr)
	}
	if entries, readErr := os.ReadDir(filepath.Join(prefix, "bin")); readErr != nil || len(entries) != 0 {
		t.Errorf("the binary's folder holds %v (%v), want nothing for iperf3", entries, readErr)
	}

	removeBinary(t.Context(), &paths.Paths{BinaryDir: filepath.Dir(seed)}, paths.ModeSystem)
	if _, statErr := os.Stat(filepath.Dir(program)); !os.IsNotExist(statErr) {
		t.Errorf("uninstall left the folder of iperf3: %v", statErr)
	}
}
