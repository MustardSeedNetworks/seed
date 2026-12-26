package main

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// The updater takes a refusal for want of room as proof that the new release has
// never answered, and may then replace its data without a copy. So the real daemon
// has to ask before it listens, and must not ask when the schema stays as it is.
func TestTheRoomIsAskedForBeforeSeedListens(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a real daemon; -short skips it")
	}
	if runtime.GOOS == "windows" {
		t.Skip("the built binary is seed.exe there")
	}
	bin := buildSeedBinary(t)
	const port, address = 19643, "127.0.0.1:19643"

	for name, behind := range map[string]bool{"a migration is pending": true, "the schema is current": false} {
		t.Run(name, func(t *testing.T) {
			runDir := t.TempDir()
			writeQuietConfig(t, filepath.Join(runDir, "seed.json"), port)
			copyDatabase(t, filepath.Join(runDir, "seed.db"), behind)
			offerNoRoom(t, bin, runDir)

			status, output := startUntilItListens(t, bin, runDir, address)
			want := stillRunning
			if behind {
				want = exitNeedsOperator
			}
			_, err := os.Stat(filepath.Join(runDir, "update-no-room.json"))
			if refused := err == nil; status != want || refused != behind {
				t.Errorf("status = %d, refused = %v, want %d and %v\n%s", status, refused, want, behind, output)
			}
		})
	}
}

// stillRunning is no exit status.
const stillRunning = -1

// startUntilItListens runs the daemon until something answers at address, and returns
// stillRunning, or until it ends before that, and returns its exit status.
func startUntilItListens(t *testing.T, bin, runDir, address string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	cmd := daemonCommand(ctx, bin, runDir)
	output, err := os.Create(filepath.Join(runDir, "daemon.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	cmd.Stdout, cmd.Stderr = output, output
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(ended)
	}()
	for {
		if conn, dialErr := net.DialTimeout("tcp", address, time.Second); dialErr == nil {
			_ = conn.Close()
			cancel()
			<-ended
			return stillRunning, readLog(output.Name())
		}
		select {
		case <-ended:
			if ctx.Err() != nil {
				t.Fatalf("it neither listened nor ended\n%s", readLog(output.Name()))
			}
			return cmd.ProcessState.ExitCode(), readLog(output.Name())
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// offerNoRoom is what the updater leaves for a release whose undoing needs more room
// than any disk has.
func offerNoRoom(t *testing.T, bin, dataDir string) {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"version": builtVersion(t, bin),
		"place":   dataDir, "copy": uint64(1) << 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dataDir, "update-undo-room.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}
