//go:build iperf3

package api

// The iperf3 listener route and the iperf job kind, driven against a genuine
// iperf3. The default suite cannot reach them: the test server never forks
// (#2530), and both answers only exist once iperf3 has run. Run by the iperf3
// job in .github/workflows/ci.yml; like the boundary suite beside the manager,
// nothing here skips.

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/csrf"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/iperf"
	"github.com/MustardSeedNetworks/seed/internal/platform/jobs"
)

func freeTCPPort(t *testing.T) int {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// listener posts a start or stop to the listener route and decodes the answer
// strictly.
func listener(t *testing.T, s *Server, req IperfServerRequest) iperf.ServerStatus {
	t.Helper()

	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	r := httptest.NewRequest(http.MethodPost, "/api/v1/iperf/server", bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.handleIperfServer(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("%s: status = %d, want 200: %s", req.Action, w.Code, w.Body.String())
	}
	var status iperf.ServerStatus
	dec := json.NewDecoder(w.Body)
	dec.DisallowUnknownFields()
	if err = dec.Decode(&status); err != nil {
		t.Fatalf("%s: decode: %v", req.Action, err)
	}
	return status
}

func TestReal_IperfListenerAndJob(t *testing.T) {
	if os.Getenv("SEED_IPERF3_TESTS") != "1" {
		t.Fatal("SEED_IPERF3_TESTS must be 1 for this suite; see the iperf3 job in .github/workflows/ci.yml")
	}

	s, runner := newJobsTestServer(t, jobs.Config{})
	s.iperf = iperfDeps{mgr: iperf.NewManager(), version: iperf.GetVersion}
	s.registerIperfKind(func() iperfClient { return s.iperfManager() })
	port := freeTCPPort(t)

	// A failed assertion must not leave the listener running on the host.
	t.Cleanup(func() { _ = s.iperfManager().StopServer() })
	started := listener(t, s, IperfServerRequest{Action: "start", Port: port})
	if !started.Running || started.Port != port || started.PID == 0 {
		t.Fatalf("start answered %+v, want running on port %d with a PID", started, port)
	}

	// The params arrive as POST /jobs hands them on: raw JSON.
	params, err := json.Marshal(IperfClientRequest{
		Server: "127.0.0.1", Port: port, Protocol: "tcp", Direction: "upload", Duration: 1, Parallel: 1,
	})
	if err != nil {
		t.Fatalf("marshal params: %v", err)
	}
	id, err := runner.Submit(iperfJobKind, json.RawMessage(params))
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	// Follow the job to its end before the listener goes away, so the stop
	// below is not racing a transfer.
	deadline := time.Now().Add(30 * time.Second)
	var job jobs.Job
	for {
		job, _ = runner.Get(id)
		if job.State == jobs.StateSucceeded {
			break
		}
		if job.State == jobs.StateFailed || job.State == jobs.StateCancelled || time.Now().After(deadline) {
			t.Fatalf("iperf job did not succeed: %+v", job)
		}
		time.Sleep(200 * time.Millisecond)
	}
	result, ok := job.Result.(IperfResultResponse)
	if !ok {
		t.Fatalf("result type = %T, want IperfResultResponse", job.Result)
	}
	if result.Bandwidth <= 0 || result.Port != port || result.Protocol != "tcp" {
		t.Errorf("result %+v, want a TCP transfer to port %d", result, port)
	}

	if stopped := listener(t, s, IperfServerRequest{Action: "stop"}); stopped != (iperf.ServerStatus{}) {
		t.Errorf("stop answered %+v, want the zero (not running) status", stopped)
	}
}

// Stopping Seed ends both iperf3 processes: the server and a client test that runs.
func TestReal_ShutdownEndsIperf3(t *testing.T) {
	s, runner := newJobsTestServer(t, jobs.Config{})
	s.iperf = iperfDeps{mgr: iperf.NewManager(), version: iperf.GetVersion}
	s.csrf = csrf.NewManager()
	s.registerIperfKind(func() iperfClient { return s.iperfManager() })
	t.Cleanup(s.iperfManager().Close)
	port := freeTCPPort(t)
	server := listener(t, s, IperfServerRequest{Action: "start", Port: port})

	params, err := json.Marshal(IperfClientRequest{
		Server: "127.0.0.1", Port: port, Protocol: "tcp", Direction: "upload", Duration: 60, Parallel: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = runner.Submit(iperfJobKind, json.RawMessage(params)); err != nil {
		t.Fatal(err)
	}
	children := func() string {
		out, _ := exec.Command("pgrep", "-P", strconv.Itoa(os.Getpid()), "iperf3").Output()
		return strings.TrimSpace(string(out))
	}
	for deadline := time.Now().Add(10 * time.Second); len(strings.Fields(children())) != 2; {
		if time.Now().After(deadline) {
			t.Fatalf("iperf3 processes %q, want the server %d and a client", children(), server.PID)
		}
		time.Sleep(50 * time.Millisecond)
	}

	if err = s.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	if left := children(); left != "" {
		t.Errorf("iperf3 processes %q still run after the stop", left)
	}
}
