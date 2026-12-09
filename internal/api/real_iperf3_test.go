//go:build iperf3

// The iperf3 listener route and the iperf job kind, driven against a genuine
// iperf3. The default suite cannot reach them: the test server never forks
// (#2530), and both answers only exist once iperf3 has run. Run by the iperf3 job in
// .github/workflows/ci.yml; like the boundary suite beside the manager,
// nothing here skips.
package api_test

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/iperf"
)

// postStrict posts body to path and decodes a `want` answer into out, refusing
// any field out does not declare.
func postStrict(t *testing.T, server *api.Server, path string, want int, body, out any) {
	t.Helper()

	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	server.Mux().ServeHTTP(w, req)
	if w.Code != want {
		t.Fatalf("POST %s: status = %d, want %d: %s", path, w.Code, want, w.Body.String())
	}
	dec := json.NewDecoder(w.Body)
	dec.DisallowUnknownFields()
	if err = dec.Decode(out); err != nil {
		t.Fatalf("POST %s: decode: %v", path, err)
	}
}

func freeTCPPort(t *testing.T) int {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func TestReal_IperfServerAndClientAnswers(t *testing.T) {
	if os.Getenv("SEED_IPERF3_TESTS") != "1" {
		t.Fatal("SEED_IPERF3_TESTS must be 1 for this suite; see the iperf3 job in .github/workflows/ci.yml")
	}

	server := api.NewTestServer()
	defer server.Close()
	port := freeTCPPort(t)

	var started iperf.ServerStatus
	postStrict(t, server, "/api/v1/iperf/server", http.StatusOK,
		api.IperfServerRequest{Action: "start", Port: port}, &started)
	if !started.Running || started.Port != port || started.PID == 0 {
		t.Fatalf("start answered %+v, want running on port %d with a PID", started, port)
	}

	var job api.JobResponse
	postStrict(t, server, "/api/v1/jobs", http.StatusCreated, map[string]any{
		"kind": "iperf",
		"params": api.IperfClientRequest{
			Server: "127.0.0.1", Port: port, Protocol: "tcp", Direction: "upload", Duration: 1, Parallel: 1,
		},
	}, &job)

	// Follow the job to its end before the listener goes away, so the stop
	// below is not racing a transfer.
	deadline := time.Now().Add(30 * time.Second)
	for job.State != "succeeded" {
		if job.State == "failed" || job.State == "cancelled" || time.Now().After(deadline) {
			t.Fatalf("iperf job did not succeed: %+v", job)
		}
		time.Sleep(200 * time.Millisecond)
		w := httptest.NewRecorder()
		server.Mux().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/jobs/"+job.ID, nil))
		job = api.JobResponse{}
		if err := json.Unmarshal(w.Body.Bytes(), &job); err != nil {
			t.Fatalf("job %s: decode: %v", job.ID, err)
		}
	}
	raw, err := json.Marshal(job.Result)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	var result api.IperfResultResponse
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&result); err != nil {
		t.Fatalf("result: decode: %v", err)
	}
	if result.Bandwidth <= 0 || result.Port != port || result.Protocol != "tcp" {
		t.Errorf("result %+v, want a TCP transfer to port %d", result, port)
	}

	var stopped iperf.ServerStatus
	postStrict(t, server, "/api/v1/iperf/server", http.StatusOK,
		api.IperfServerRequest{Action: "stop"}, &stopped)
	if stopped != (iperf.ServerStatus{}) {
		t.Errorf("stop answered %+v, want the zero (not running) status", stopped)
	}
}
