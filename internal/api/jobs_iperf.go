package api

// jobs_iperf.go registers the iperf3 client test as a unified job kind
// (ADR-0005), the second real long-op on the runner after speedtest. iperf3 has
// no native Go protocol library, so the existing wrapper drives the bundled
// binary via exec.CommandContext — which already gives real subprocess
// cancellation through the job's context. It is the only way to run a client
// test; its own run and status routes retired with the Phase 7 cutover
// (S6-3c).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/iperf"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/platform/jobs"
)

const (
	// iperfJobKind is the registered kind name for an iperf3 client test.
	iperfJobKind = "iperf"

	// iperfProgressPoll is how often the kind samples the client's phase
	// progress to report it onto the job.
	iperfProgressPoll = 250 * time.Millisecond

	// iperfProgressMax is the client's progress scale (0–100); the job model
	// reports a [0,1] fraction.
	iperfProgressMax = 100.0

	// iperfTimeoutPaddingSec is how long past the test's duration a run may
	// take to connect and report.
	iperfTimeoutPaddingSec = 30
)

// errIperfRunning refuses a second iperf3 client test while one runs.
var errIperfRunning = apierr.New(apierr.Conflict, "An iperf3 test is already running.",
	"Wait for it to finish; its result shows on the Performance card.")

// IperfProgressResponse is a running iperf3 test's job detail: the phase it
// is in and its progress through the run (0–100).
type IperfProgressResponse struct {
	Phase    string  `json:"phase"    jsonschema:"enum=idle,enum=connecting,enum=testing,enum=complete"`
	Progress float64 `json:"progress"`
}

// iperfClient is the slice of [iperf.Manager] behaviour the job kind needs.
// Depending on an interface keeps the kind unit-testable without launching the
// iperf3 binary and isolates the kind from the wrapper's other concerns.
type iperfClient interface {
	RunClient(ctx context.Context, config *iperf.ClientConfig) (*iperf.Result, error)
	GetClientStatus() iperf.ClientStatus
}

// newIperfHandler returns the job Handler for the "iperf" kind. The job params
// are an IperfClientRequest; newClient returns the manager to run it on. The
// handler runs the test, samples its phase progress
// onto the job, and returns the result as an IperfResultResponse.
func newIperfHandler(newClient func() iperfClient) jobs.DetailedHandler {
	return func(ctx context.Context, params any, report func(float64), detail func(any)) (any, error) {
		req, err := decodeIperfParams(params)
		if err != nil {
			return nil, err
		}
		// Semantic validation lives with the domain, not the generic /jobs
		// surface: a bad request surfaces as a failed job, not a panic.
		if verr := validateIperfClientRequest(&req); verr != nil {
			return nil, verr
		}

		config := iperf.ClientConfig{
			Server:    req.Server,
			Port:      req.Port,
			Protocol:  req.Protocol,
			Reverse:   req.Reverse,
			Direction: req.Direction,
			Duration:  req.Duration,
			Parallel:  req.Parallel,
		}

		client := newClient()
		if client.GetClientStatus().Running {
			return nil, errIperfRunning
		}
		// The runner puts no limit on a job; the test's own duration plus a
		// margin for connecting and the final report bounds it, so a peer that
		// stops answering cannot hold the manager.
		ctx, cancel := context.WithTimeout(ctx,
			time.Duration(req.Duration+iperfTimeoutPaddingSec)*time.Second)
		defer cancel()
		type outcome struct {
			res *iperf.Result
			err error
		}
		done := make(chan outcome, 1)
		go func() {
			res, runErr := client.RunClient(ctx, &config)
			done <- outcome{res: res, err: runErr}
		}()

		ticker := time.NewTicker(iperfProgressPoll)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				st := client.GetClientStatus()
				report(st.Progress / iperfProgressMax)
				detail(IperfProgressResponse{Phase: st.Phase, Progress: st.Progress})
			case out := <-done:
				if out.err != nil {
					return nil, out.err
				}
				report(1)
				return toIperfResultResponse(out.res), nil
			}
		}
	}
}

// decodeIperfParams parses the opaque job params into an IperfClientRequest.
func decodeIperfParams(params any) (IperfClientRequest, error) {
	raw, ok := params.(json.RawMessage)
	if !ok || len(raw) == 0 {
		return IperfClientRequest{}, errors.New("iperf job requires params")
	}
	var req IperfClientRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return IperfClientRequest{}, fmt.Errorf("invalid iperf params: %w", err)
	}
	return req, nil
}

// registerIperfKind registers the iperf kind with an injectable client factory
// (the seam that makes the wiring testable without the binary).
func (s *Server) registerIperfKind(newClient func() iperfClient) {
	if err := s.jobsRunner().RegisterDetailed(iperfJobKind, newIperfHandler(newClient)); err != nil {
		logging.GetLogger().Error("failed to register iperf job kind", "error", err)
	}
}
