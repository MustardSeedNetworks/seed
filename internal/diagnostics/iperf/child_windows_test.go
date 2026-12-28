package iperf_test

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/iperf"
)

// TestServeUntilKilled is the Seed that the test below kills.
func TestServeUntilKilled(t *testing.T) {
	program, port := os.Getenv("SERVE_IPERF3"), os.Getenv("SERVE_PORT")
	if program == "" {
		t.Skip("run by TestServerEndsWithAKilledSeed")
	}
	iperf.SetIperfBinaryPath(program)
	number, err := strconv.Atoi(port)
	if err != nil {
		t.Fatal(err)
	}
	manager := iperf.NewManager()
	if err = manager.StartServer(number); err != nil {
		t.Fatal(err)
	}
	if _, err = fmt.Fprintln(os.Stdout, "pid", manager.GetServerStatus().PID); err != nil {
		t.Fatal(err)
	}
	select {}
}

func TestServerEndsWithAKilledSeed(t *testing.T) {
	port := freePort(t)
	seed := exec.Command(os.Args[0], "-test.run=^TestServeUntilKilled$")
	seed.Env = append(os.Environ(), "SERVE_IPERF3="+fakeIperf3(t), "SERVE_PORT="+strconv.Itoa(port))
	out, err := seed.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = seed.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = seed.Process.Kill() })

	pid := 0
	for lines := bufio.NewScanner(out); pid == 0 && lines.Scan(); {
		if number, ok := strings.CutPrefix(lines.Text(), "pid "); ok {
			pid, _ = strconv.Atoi(number)
		}
	}
	if pid == 0 || !processAlive(pid) {
		t.Fatalf("no server started (process %d)", pid)
	}

	if err = seed.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = seed.Wait()
	waitUntil(t, "the server to end with its Seed", func() bool { return !processAlive(pid) })
}
