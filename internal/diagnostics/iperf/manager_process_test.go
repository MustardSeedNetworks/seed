package iperf_test

import (
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/iperf"
)

// Manager tests that drive a real child process without requiring iperf3.
//
// These used to be gated on SKIP_IPERF_TEST (which CI sets to 1 in both jobs)
// and on `iperf.CheckInstalled()`, and the ones that did run treated a failure
// to start as an acceptable outcome — "may fail due to permissions or binary
// issues - that's OK". A test that accepts both outcomes cannot fail.
//
// findIperf3Binary returns the cached path first, so pointing the cache at a
// stand-in binary needs no production change. The stand-in is a real process
// that really binds the port it is given, so the spawn, the readiness wait, the
// PID, the Wait monitor and the Kill are all exercised for real. Only the
// iperf3 protocol is absent, and that belongs in the iperf3-required CI job.

// fakeIperf3 builds the stand-in binary into the test's own temp dir and
// returns its path. Built per test rather than cached in a package-level
// variable: Go's build cache makes the repeat builds cheap, and the alternative
// needs mutable globals that outlive the test that created them.
//
// A build failure fails the test — there is nothing to skip for, since the
// toolchain running the test is the one that builds it.
func fakeIperf3(t *testing.T) string {
	t.Helper()

	out := filepath.Join(t.TempDir(), "iperf3")
	if runtime.GOOS == "windows" {
		out += ".exe"
	}

	cmd := exec.Command("go", "build", "-o", out, "./testdata/fakeiperf3")
	if combined, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building the stand-in iperf3 binary: %v\n%s", err, combined)
	}

	// macOS checks a new program at its first start, which can take longer than
	// StartServer waits. So that start happens here.
	first := exec.Command(out)
	first.Env = append(os.Environ(), "FAKE_IPERF3_MODE=exit-nonzero")
	if err := first.Run(); first.ProcessState == nil {
		t.Fatalf("starting the stand-in iperf3 binary: %v", err)
	}

	return out
}

// useFakeIperf3 points the package's cached binary path at the stand-in for the
// duration of one test, restoring whatever was there before.
func useFakeIperf3(t *testing.T) {
	t.Helper()

	iperf.KeepIperfBinary(t)
	iperf.SetIperfBinaryPath(fakeIperf3(t))
}

// freePort returns a port nothing is listening on. The listener is closed
// before returning, so the port is free for the child process to bind.
func freePort(t *testing.T) int {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserving a port: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if closeErr := listener.Close(); closeErr != nil {
		t.Fatalf("releasing the reserved port: %v", closeErr)
	}

	return port
}

// portAccepts reports whether something is listening on the port right now.
func portAccepts(port int) bool {
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 500*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()

	return true
}

// waitUntil polls until cond holds, failing with msg if it never does. Used
// instead of a fixed sleep so the test tracks observable state.
func waitUntil(t *testing.T, msg string, cond func() bool) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}

	t.Fatalf("timed out waiting for %s", msg)
}

func TestStartServer_StartsAListeningProcess(t *testing.T) {
	useFakeIperf3(t)
	manager := iperf.NewManager()
	port := freePort(t)

	if err := manager.StartServer(port); err != nil {
		t.Fatalf("StartServer(%d): %v", port, err)
	}
	t.Cleanup(func() { _ = manager.StopServer() })

	status := manager.GetServerStatus()
	if !status.Running {
		t.Error("status.Running = false after a successful start")
	}
	if status.Port != port {
		t.Errorf("status.Port = %d, want %d", status.Port, port)
	}
	if status.PID <= 0 {
		t.Errorf("status.PID = %d, want the child's pid", status.PID)
	}
	// The status is only worth anything if something is actually listening.
	if !portAccepts(port) {
		t.Errorf("nothing is listening on port %d despite status.Running", port)
	}
}

// iperf3 serves one test at a time and takes any connection as a client, so a
// readiness check that dials the port ties the server up and the operator's
// first client can be refused while it resets (seed#3342). Only the test's own
// connection may reach the server.
func TestStartServer_NeverDialsTheServer(t *testing.T) {
	useFakeIperf3(t)
	connFile := filepath.Join(t.TempDir(), "conns")
	t.Setenv("FAKE_IPERF3_CONNFILE", connFile)
	manager := iperf.NewManager()
	port := freePort(t)

	if err := manager.StartServer(port); err != nil {
		t.Fatalf("StartServer(%d): %v", port, err)
	}
	t.Cleanup(func() { _ = manager.StopServer() })

	conn, err := net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		t.Fatalf("dialing the started server: %v", err)
	}
	client := conn.LocalAddr().String()
	_ = conn.Close()

	var accepted []string
	waitUntil(t, "the server to record the test's connection", func() bool {
		content, readErr := os.ReadFile(connFile)
		if readErr != nil {
			return false
		}
		accepted = strings.Fields(string(content))

		return slices.Contains(accepted, client)
	})
	if len(accepted) != 1 {
		t.Errorf("server accepted %v, want only the test's connection %s", accepted, client)
	}
}

func TestStopServer_KillsTheProcessAndFreesThePort(t *testing.T) {
	useFakeIperf3(t)
	manager := iperf.NewManager()
	port := freePort(t)

	if err := manager.StartServer(port); err != nil {
		t.Fatalf("StartServer(%d): %v", port, err)
	}
	pid := manager.GetServerStatus().PID

	if err := manager.StopServer(); err != nil {
		t.Fatalf("StopServer: %v", err)
	}

	if manager.GetServerStatus().Running {
		t.Error("status.Running = true after StopServer")
	}
	// The half that matters: a stop that leaves the child alive holds the port
	// and the next start fails for a reason nobody can see. processAlive uses
	// signal 0, which also succeeds on a zombie — so this catches a child that
	// was killed but never reaped, not only one still running.
	waitUntil(t, "the port to be released", func() bool { return !portAccepts(port) })
	waitUntil(t, "the child process to be gone", func() bool { return !processAlive(pid) })
}

func TestStartServer_RefusesASecondStart(t *testing.T) {
	useFakeIperf3(t)
	manager := iperf.NewManager()
	port := freePort(t)

	if err := manager.StartServer(port); err != nil {
		t.Fatalf("StartServer(%d): %v", port, err)
	}
	t.Cleanup(func() { _ = manager.StopServer() })

	err := manager.StartServer(freePort(t))
	if err == nil {
		t.Fatal("a second StartServer returned nil, want an error")
	}
	if !strings.Contains(err.Error(), "already running") {
		t.Errorf("error = %v, want it to say the server is already running", err)
	}
	// The first server must be untouched by the refused second start.
	if got := manager.GetServerStatus().Port; got != port {
		t.Errorf("status.Port = %d, want the original %d", got, port)
	}
}

func TestStartServer_RejectsAnInvalidPortBeforeSpawning(t *testing.T) {
	useFakeIperf3(t)
	manager := iperf.NewManager()

	for _, port := range []int{0, -1, 70000} {
		if err := manager.StartServer(port); err == nil {
			_ = manager.StopServer()
			t.Errorf("StartServer(%d) returned nil, want a validation error", port)
		}
		if manager.GetServerStatus().Running {
			t.Errorf("status.Running = true after a rejected port %d", port)
			_ = manager.StopServer()
		}
	}
}

func TestStartServer_ReportsABinaryThatExitsImmediately(t *testing.T) {
	useFakeIperf3(t)
	t.Setenv("FAKE_IPERF3_MODE", "exit-nonzero")
	manager := iperf.NewManager()
	port := freePort(t)

	err := manager.StartServer(port)
	if err == nil {
		_ = manager.StopServer()
		t.Fatal("StartServer returned nil for a binary that exits immediately")
	}
	if !strings.Contains(err.Error(), "exited before listening") {
		t.Errorf("error = %v, want it to say the server exited", err)
	}
	if manager.GetServerStatus().Running {
		t.Error("status.Running = true after a failed start")
	}
}

func TestStartServer_KillsAProcessThatNeverListens(t *testing.T) {
	// The leak this guards: the child starts fine but never binds, the
	// readiness wait times out, and the process is left running for the life of
	// the daemon.
	useFakeIperf3(t)
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	t.Setenv("FAKE_IPERF3_MODE", "never-listen")
	t.Setenv("FAKE_IPERF3_PIDFILE", pidFile)
	manager := iperf.NewManager()
	port := freePort(t)

	err := manager.StartServer(port)
	if err == nil {
		_ = manager.StopServer()
		t.Fatal("StartServer returned nil though nothing ever listened")
	}
	if !strings.Contains(err.Error(), "failed to start listening") {
		t.Errorf("error = %v, want it to name the readiness failure", err)
	}
	if manager.GetServerStatus().Running {
		t.Error("status.Running = true after the readiness wait failed")
	}

	// Asserting the error is not enough: the child was spawned, and a failed
	// start that returns without killing it leaves a process running for the
	// life of the daemon. Read the pid the child recorded and check it is gone.
	pid := readPID(t, pidFile)
	waitUntil(t, "the abandoned child to be killed", func() bool { return !processAlive(pid) })
}

// readPID reads the pid the stand-in binary recorded for itself.
func readPID(t *testing.T, path string) int {
	t.Helper()

	var raw []byte
	waitUntil(t, "the child to record its pid", func() bool {
		content, err := os.ReadFile(path)
		if err != nil {
			return false
		}
		raw = content

		return len(raw) > 0
	})

	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatalf("parsing recorded pid %q: %v", raw, err)
	}

	return pid
}

func TestStopServer_OnAStoppedManager(t *testing.T) {
	manager := iperf.NewManager()

	if err := manager.StopServer(); err == nil {
		t.Fatal("StopServer on a manager that never started returned nil, want an error")
	}
}

// TestStartServer_StaleMonitorDoesNotClearStatus pins the invariant the
// restart loop below can only catch by luck.
//
// StopServer kills the process, which is what makes the previous server's
// monitor goroutine return from cmd.Wait(). That goroutine then takes the lock
// and reports the process as stopped. If the operator has already restarted,
// it clears the status of the server that replaced it: StopServer answers
// "server not running" while an iperf3 process is up and holding the port, and
// the UI shows stopped for a server that is running.
//
// The hook holds the stale monitor at exactly that point so the ordering is
// decided by the test rather than by the scheduler. Restarting quickly and
// hoping is not a test: it passes whether or not the guard is there.
func TestStartServer_StaleMonitorDoesNotClearStatus(t *testing.T) {
	useFakeIperf3(t)
	manager := iperf.NewManager()
	port := freePort(t)
	t.Cleanup(func() { _ = manager.StopServer() })

	release := make(chan struct{})
	held := make(chan struct{})
	finished := make(chan struct{})
	var heldOnce, doneOnce sync.Once
	manager.SetMonitorPhaseHook(func(phase string) {
		switch phase {
		case "waited":
			// Only the first monitor is held; later ones run straight through.
			first := false
			heldOnce.Do(func() { first = true })
			if !first {
				return
			}
			close(held)
			<-release
		case "done":
			doneOnce.Do(func() { close(finished) })
		}
	})

	if err := manager.StartServer(port); err != nil {
		t.Fatalf("StartServer(%d): %v", port, err)
	}
	if err := manager.StopServer(); err != nil {
		t.Fatalf("StopServer: %v", err)
	}

	// The first monitor is now parked between Wait and the lock.
	<-held
	waitUntil(t, "the port to be released", func() bool { return !portAccepts(port) })

	if err := manager.StartServer(port); err != nil {
		t.Fatalf("restart StartServer(%d): %v", port, err)
	}

	// Let the stale monitor proceed, now that a different server is current,
	// and wait for it to finish. Asserting straight after close(release)
	// races the monitor to the check and passes with the guard removed --
	// which is exactly what the first version of this test did.
	close(release)
	<-finished

	if status := manager.GetServerStatus(); !status.Running {
		t.Fatal("a stale monitor cleared the restarted server's Running status")
	}
	if err := manager.StopServer(); err != nil {
		t.Fatalf("StopServer after restart: %v", err)
	}
}

func TestStartServer_CanRestartOnTheSamePort(t *testing.T) {
	// Restart is the operator's first move after a bad run, and it only works
	// if the previous stop actually released the port.
	useFakeIperf3(t)
	manager := iperf.NewManager()
	port := freePort(t)

	// Without this, a t.Fatalf between Start and Stop leaves the child running
	// for the life of the machine, holding the port. That is not hypothetical:
	// it happened while writing these tests and produced an intermittent
	// bind failure in a later run.
	t.Cleanup(func() { _ = manager.StopServer() })

	for attempt := 1; attempt <= 3; attempt++ {
		if err := manager.StartServer(port); err != nil {
			t.Fatalf("attempt %d: StartServer(%d): %v", attempt, port, err)
		}
		if !portAccepts(port) {
			t.Fatalf("attempt %d: nothing listening on %d", attempt, port)
		}
		if err := manager.StopServer(); err != nil {
			t.Fatalf("attempt %d: StopServer: %v", attempt, err)
		}
		waitUntil(t, "the port to be released", func() bool { return !portAccepts(port) })
	}
}

func TestCloseEndsTheServerAndStartsNoOther(t *testing.T) {
	useFakeIperf3(t)
	manager := iperf.NewManager()
	port := freePort(t)
	if err := manager.StartServer(port); err != nil {
		t.Fatalf("StartServer(%d): %v", port, err)
	}
	pid := manager.GetServerStatus().PID

	manager.Close()

	if processAlive(pid) {
		t.Errorf("process %d still runs when Close has returned", pid)
	}
	if portAccepts(port) {
		t.Errorf("something still listens on port %d when Close has returned", port)
	}
	if err := manager.StartServer(port); err == nil {
		t.Error("a closed manager started a server")
		_ = manager.StopServer()
	}
}

func TestStartServerNamesTheProgramOnItsPort(t *testing.T) {
	useFakeIperf3(t)
	port := freePort(t)
	earlier := iperf.NewManager()
	if err := earlier.StartServer(port); err != nil {
		t.Fatalf("StartServer(%d): %v", port, err)
	}
	t.Cleanup(earlier.Close)

	err := iperf.NewManager().StartServer(port)

	held, ok := errors.AsType[*iperf.PortHeldError](err)
	if !ok {
		t.Fatalf("error = %v, want a PortHeldError", err)
	}
	if held.PID != earlier.GetServerStatus().PID || held.Port != port || !strings.HasPrefix(held.Program, "iperf3") {
		t.Errorf("got %+v, want iperf3, process %d on port %d", held, earlier.GetServerStatus().PID, port)
	}
}
