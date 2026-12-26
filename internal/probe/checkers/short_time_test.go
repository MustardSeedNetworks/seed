// SPDX-License-Identifier: BUSL-1.1

package checkers_test

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/probe"
	"github.com/MustardSeedNetworks/seed/internal/probe/checkers"
)

// This computer and its network answer in less than one millisecond, which is a time and
// not none.
func TestAShortAnswerHasATime(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	host, port, err := net.SplitHostPort(server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	tcp := probe.Probe{Kind: "tcp", Target: host, Params: json.RawMessage(`{"port":` + port + `}`)}
	web := probe.Probe{Kind: "http", Target: server.URL}
	for range 50 {
		if r := checkers.NewTCPChecker().Run(t.Context(), tcp); !r.Success || r.LatencyMs <= 0 {
			t.Fatalf("TCP check = %+v, want one that took a time", r)
		}
		r := checkers.NewHTTPChecker(inTheClear).Run(t.Context(), web)
		var meta struct {
			Timings map[string]float64 `json:"timings_ms"`
		}
		if err = json.Unmarshal(r.Metadata, &meta); err != nil {
			t.Fatal(err)
		}
		if !r.Success || r.LatencyMs <= 0 || meta.Timings["tcp"] <= 0 || meta.Timings["ttfb"] < meta.Timings["tcp"] {
			t.Fatalf("web check = %+v with %v, want times for it, its connection and its answer", r, meta.Timings)
		}
	}
}
