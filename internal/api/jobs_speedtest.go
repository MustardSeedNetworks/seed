package api

// jobs_speedtest.go registers the speed test as a unified job kind (ADR-0005):
// "speedtest", run, followed and cancelled through /jobs. It is the only way
// to run one; its own run and status routes retired with the Phase 7 cutover
// (S6-3c).

import (
	"context"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/multicast"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/qos"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/speedtest"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/platform/jobs"
)

const (
	// speedtestJobKind is the registered kind name for a speedtest job.
	speedtestJobKind = "speedtest"

	// speedtestProgressPoll is how often the kind samples the tester's phase
	// progress to report it onto the job.
	speedtestProgressPoll = 250 * time.Millisecond

	// speedtestProgressMax is the tester's progress scale (0–100); the job model
	// reports a [0,1] fraction.
	speedtestProgressMax = 100.0

	// speedtestTimeout bounds one run. A test takes 30–60 s; the runner puts no
	// limit on a job, and a stalled server must not hold the tester forever.
	speedtestTimeout = 2 * time.Minute
)

// errSpeedtestRunning refuses a second speed test while one runs: two at once
// would share the link and halve each other's result.
var errSpeedtestRunning = apierr.New(apierr.Conflict, "A speed test is already running.",
	"Wait for it to finish; its result shows on the Performance card.")

// SpeedtestProgressResponse is a running speed test's job detail: the phase
// it is in, its progress through the run (0–100), and the rate it is
// measuring now in each direction, in Mbps.
type SpeedtestProgressResponse struct {
	Phase    string  `json:"phase"    jsonschema:"enum=idle,enum=finding_server,enum=testing_latency,enum=testing_download,enum=testing_upload,enum=complete"`
	Progress float64 `json:"progress"`
	Download float64 `json:"download"`
	Upload   float64 `json:"upload"`
}

// speedTester is the slice of [speedtest.Tester] behaviour the job kind needs.
// Depending on an interface keeps the kind unit-testable without the network and
// leaves room to swap the implementation (e.g. a home-grown tester) without
// touching the kind, the runner, or the HTTP surface.
type speedTester interface {
	RunTest(ctx context.Context) (*speedtest.Result, error)
	GetStatus() speedtest.Status
}

// newSpeedtestHandler returns the job Handler for the "speedtest" kind. newTester
// returns the tester to run. The handler runs the test, samples its phase progress onto the job,
// hands a finished result to keep, and returns it as a SpeedtestResponse; a
// cancelled job context unwinds the underlying run at its next phase boundary.
func newSpeedtestHandler(
	newTester func() speedTester,
	keep func(context.Context, *speedtest.Result),
) jobs.DetailedHandler {
	return func(ctx context.Context, _ any, report func(float64), detail func(any)) (any, error) {
		tester := newTester()
		if tester.GetStatus().Running {
			return nil, errSpeedtestRunning
		}
		ctx, cancel := context.WithTimeout(ctx, speedtestTimeout)
		defer cancel()

		type outcome struct {
			res *speedtest.Result
			err error
		}
		done := make(chan outcome, 1)
		go func() {
			res, err := tester.RunTest(ctx)
			done <- outcome{res: res, err: err}
		}()

		ticker := time.NewTicker(speedtestProgressPoll)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				st := tester.GetStatus()
				report(st.Progress / speedtestProgressMax)
				detail(SpeedtestProgressResponse{
					Phase: st.Phase, Progress: st.Progress,
					Download: st.CurrentDownload, Upload: st.CurrentUpload,
				})
			case out := <-done:
				if out.err != nil {
					return nil, out.err
				}
				keep(ctx, out.res)
				report(1)
				return toSpeedtestResponse(out.res), nil
			}
		}
	}
}

// registerJobKinds registers the built-in job kinds on the runner at startup.
func (s *Server) registerJobKinds() {
	// The server's own tester and manager, not one per job: they carry the
	// configured speed test server and the last result the exports read, and
	// each refuses a second run while one is in progress.
	s.registerSpeedtestKind(func() speedTester { return s.speedtestTester() })
	s.registerIperfKind(func() iperfClient { return s.iperfManager() })
	s.registerVulnScanKind(func() vulnScanService {
		return serverVulnScanService{scanner: s.vulnScanner(), devices: s.deviceDiscovery()}
	})
	s.registerEngineScanKind(func() engineScanner { return s.discoveryEngine() })
	s.registerBluetoothScanKind(func() bluetoothScannerService { return s.bluetoothScanner() })
	s.registerWiFiDiscoveryScanKind(func() wifiDiscoveryBridge { return s.wifiBridge() })
	s.registerPathMonitorKind(defaultPathTracer)
	s.registerPathDiscoveryKinds(discovery.TraceFlow, discovery.MeasurePathMTU)
	s.registerDeviceScanKind(func() deviceScanService { return s.deviceDiscovery() })
	// Each kind that opens a host interface checks its approval just before
	// it does, so a withdrawn approval stops the next run (D-SEED-128).
	multicastApproved := s.interfaceGate(actionMulticast)
	s.registerMulticastListenKind(func(
		ctx context.Context, req multicast.ListenRequest, joined func(),
	) (*multicast.ListenResult, error) {
		if req.Interface != "" {
			if err := multicastApproved(req.Interface); err != nil {
				return nil, err
			}
		}
		return multicast.Listen(ctx, req, joined)
	})
	s.registerMulticastObserveKind(func(
		ctx context.Context,
		req multicast.ObserveRequest,
		report func(float64),
	) (*multicast.ObserveResult, error) {
		if req.Interface != "" {
			if err := multicastApproved(req.Interface); err != nil {
				return nil, err
			}
		}
		return multicast.Observe(ctx, defaultCaptureOpener(), req, report)
	})
	s.registerQoSKinds(
		qos.Send,
		qos.Listen,
		func(ctx context.Context, req qos.SingleHostRequest) (*qos.SingleHostResult, error) {
			if refusal := s.qosRefusal(i18n.NewLocalizer(i18n.DefaultLanguage), req); refusal != nil {
				return nil, refusal
			}
			return qos.SingleHost(ctx, defaultCaptureOpener(), req)
		},
	)
	s.registerDefaultPacketCaptureKind()
	s.registerDeviceConfigKind()
	s.registerDeviceConfigPushKind()
	s.registerAutotestKind()
	s.registerWMIKind()
}

// registerSpeedtestKind registers the speedtest kind with an injectable tester
// factory (the seam that makes the wiring testable without the network).
func (s *Server) registerSpeedtestKind(newTester func() speedTester) {
	if err := s.jobsRunner().
		RegisterDetailed(speedtestJobKind, newSpeedtestHandler(newTester, s.recordSpeedtest)); err != nil {
		logging.GetLogger().Error("failed to register speedtest job kind", "error", err)
	}
}
