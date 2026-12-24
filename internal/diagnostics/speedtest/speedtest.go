// Package speedtest wraps the showwin/speedtest-go library to provide internet speed testing
// with progress tracking and server selection. Tests measure upload/download bandwidth
// and latency to speedtest.net servers worldwide.
//
// Test phases:
//  1. Finding server: Discovers nearby speedtest servers based on ping latency
//  2. Testing latency: Performs ICMP pings to selected server
//  3. Testing download: Downloads data to measure download bandwidth
//  4. Testing upload: Uploads data to measure upload bandwidth
//  5. Complete: Final results available
//
// Features:
//   - Automatic server selection based on lowest latency
//   - Optional manual server selection via server ID
//   - Real-time progress updates via Status
//   - Thread-safe concurrent access to status and results
//   - Cancellable at any point via [context.Context]
//
// Performance considerations:
//   - Tests consume significant bandwidth (multiple MB of data transfer)
//   - Test duration: typically 10-30 seconds depending on connection speed
//   - Only one test should run at a time (enforced via Running flag)
//   - Rate-limited in the API layer to prevent abuse
//
// Security considerations:
//   - Tests connect to external speedtest.net servers (third-party infrastructure)
//   - Data transferred during tests is non-sensitive (random data)
//   - Server selection verifies certificates (HTTPS)
//   - No user data or credentials are transmitted
//
// Typical usage:
//
//	tester := speedtest.NewTester()
//	result, err := tester.RunTest(context.Background())
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Printf("Download: %.2f Mbps, Upload: %.2f Mbps\n", result.Download, result.Upload)
package speedtest

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path"
	"sync"
	"sync/atomic"
	"time"

	"github.com/showwin/speedtest-go/speedtest"

	"github.com/MustardSeedNetworks/seed/internal/outbound"
)

// Test phase progress percentage constants.
const (
	progressFindingServer   = 10
	progressTestingLatency  = 20
	progressTestingDownload = 40
	progressTestingUpload   = 70
	progressComplete        = 100
)

// Timing and conversion constants.
const (
	// idleResetDelay is the delay before resetting status to idle after test completion.
	idleResetDelay = 2 * time.Second
	// retryPause is how long a measurement worker waits after a request that
	// failed. The library's workers repeat until its capture time is up, with no
	// pause of their own, so without it a refusing server is hammered and a
	// cancelled run spins.
	retryPause = 100 * time.Millisecond
)

// Result contains the complete speedtest results including bandwidth, latency, and server information.
//
// All bandwidth values are in megabits per second (Mbps). Latency is in milliseconds (ms).
// The result includes metadata about the test server (name, location, distance) for
// troubleshooting and reporting purposes.
//
// Typical values:
//   - Residential DSL: 10-25 Mbps download, 1-5 Mbps upload
//   - Cable: 100-400 Mbps download, 10-35 Mbps upload
//   - Fiber: 500-1000+ Mbps symmetric
//   - Mobile 4G: 20-100 Mbps download, 10-50 Mbps upload
//   - Mobile 5G: 100-1000+ Mbps download, 50-100+ Mbps upload
type Result struct {
	Download     float64   `json:"download"` // Mbps
	Upload       float64   `json:"upload"`   // Mbps
	Latency      float64   `json:"latency"`  // ms
	Server       string    `json:"server"`   // Server name
	Location     string    `json:"location"` // Server location
	Host         string    `json:"host"`     // Server host
	Distance     float64   `json:"distance"` // km
	Timestamp    time.Time `json:"timestamp"`
	TestDuration float64   `json:"testDuration"` // seconds
}

// Status represents the current test status.
type Status struct {
	Running         bool    `json:"running"`
	Phase           string  `json:"phase"`           // "idle", "finding_server", "testing_latency", "testing_download", "testing_upload", "complete"
	Progress        float64 `json:"progress"`        // 0-100
	CurrentDownload float64 `json:"currentDownload"` // Live download speed in Mbps during test
	CurrentUpload   float64 `json:"currentUpload"`   // Live upload speed in Mbps during test
}

// Tester handles speedtest operations.
type Tester struct {
	mu         sync.RWMutex
	status     Status
	lastResult *Result
	serverID   string // Optional: specific server ID to use

	transport http.RoundTripper
	capture   time.Duration // how long each direction is measured; 0 is the library's own
}

// NewTester creates a new speedtest tester.
func NewTester() *Tester {
	return NewTesterWithConfig("")
}

// NewTesterWithConfig creates a new speedtest tester with a specific server ID.
func NewTesterWithConfig(serverID string) *Tester {
	return &Tester{
		status:    Status{Phase: "idle"},
		serverID:  serverID,
		transport: http.DefaultTransport,
	}
}

// GetStatus returns the current test status.
func (t *Tester) GetStatus() Status {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.status
}

// GetLastResult returns the last test result.
func (t *Tester) GetLastResult() *Result {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.lastResult
}

// SetServerID sets a specific server ID to use for tests.
func (t *Tester) SetServerID(id string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.serverID = id
}

func (t *Tester) setStatus(phase string, progress float64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.status.Phase = phase
	t.status.Progress = progress
}

func (t *Tester) setRunning(running bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.status.Running = running
}

func (t *Tester) setCurrentSpeeds(download, upload float64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.status.CurrentDownload = download
	t.status.CurrentUpload = upload
}

// measureTransport carries one run's requests. The library ignores the status
// of a download, so a server's error pages would be measured as data; here a
// refusal is an error.
type measureTransport struct {
	next    http.RoundTripper
	refused atomic.Bool // an upload got an error page for an answer
}

func (m *measureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("User-Agent", speedtest.DefaultUserAgent)
	resp, err := m.next.RoundTrip(req)
	if err != nil {
		time.Sleep(retryPause)
		if ctxErr := req.Context().Err(); ctxErr != nil {
			return nil, ctxErr
		}
		// The client adds the test server's address, which is public.
		return nil, errors.New(outbound.RequestError(err))
	}
	// Any answer to the latency probe times the round trip.
	if resp.StatusCode < http.StatusBadRequest || path.Base(req.URL.Path) == "latency.txt" {
		return resp, nil
	}
	if req.Method == http.MethodPost {
		m.refused.Store(true)
	}
	_ = resp.Body.Close()
	time.Sleep(retryPause)
	return nil, fmt.Errorf("%s answered %s", req.URL.Host, resp.Status)
}

// untilDone runs one phase and returns when it ends or when ctx does. The
// library measures for a fixed time whatever happens to the context, so a
// cancelled phase is left to run out: its requests carry ctx and fail at once.
func untilDone(ctx context.Context, phase func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- phase() }()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-done:
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
}

// newClient returns a library client whose requests go through via.
func (t *Tester) newClient(via *measureTransport) *speedtest.Speedtest {
	client := speedtest.New(speedtest.WithDoer(&http.Client{Transport: via}))
	if t.capture > 0 {
		client.SetCaptureTime(t.capture)
	}
	return client
}

// findTestServer returns the configured server, or the one that answers fastest.
func (t *Tester) findTestServer(ctx context.Context, via *measureTransport) (*speedtest.Server, error) {
	client := t.newClient(via)

	t.mu.RLock()
	serverID := t.serverID
	t.mu.RUnlock()
	if serverID != "" {
		server, err := client.FetchServerByIDContext(ctx, serverID)
		if err != nil {
			return nil, fmt.Errorf("failed to find speed test server %s: %w", serverID, err)
		}
		return server, nil
	}

	serverList, err := client.FetchServerListContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch servers: %w", err)
	}
	targets, err := serverList.FindServer(nil)
	if err != nil {
		return nil, fmt.Errorf("failed to find server: %w", err)
	}
	return targets[0], nil
}

// showSpeeds updates the live rates of the run ctx belongs to, in Mbps. A
// cancelled run's last measurements must not show on the run after it.
func (t *Tester) showSpeeds(ctx context.Context, download, upload float64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if ctx.Err() == nil {
		t.status.CurrentDownload = download
		t.status.CurrentUpload = upload
	}
}

// runDownloadTest performs the download test with live speed updates.
func (t *Tester) runDownloadTest(ctx context.Context, server *speedtest.Server) error {
	t.setStatus("testing_download", progressTestingDownload)
	t.setCurrentSpeeds(0, 0)

	server.Context.SetCallbackDownload(func(rate speedtest.ByteRate) { t.showSpeeds(ctx, rate.Mbps(), 0) })
	if err := untilDone(ctx, func() error { return server.DownloadTestContext(ctx) }); err != nil {
		return err
	}
	// The library reports a measurement that moved nothing as a rate of zero or less.
	if server.DLSpeed <= 0 {
		return fmt.Errorf("no data could be downloaded from %s", server.Host)
	}
	t.setCurrentSpeeds(server.DLSpeed.Mbps(), 0)
	return nil
}

// runUploadTest performs the upload test with live speed updates. The library
// counts an upload once the server has answered it, and sends several 1 MB ones
// side by side, so on a slow uplink none may end in time: then one is sent at a
// time.
func (t *Tester) runUploadTest(ctx context.Context, server *speedtest.Server, via *measureTransport) error {
	t.setStatus("testing_upload", progressTestingUpload)

	download := server.DLSpeed.Mbps()
	upload := func() error {
		server.Context.SetCallbackUpload(func(rate speedtest.ByteRate) { t.showSpeeds(ctx, download, rate.Mbps()) })
		return untilDone(ctx, func() error { return server.UploadTestContext(ctx) })
	}
	if err := upload(); err != nil {
		return err
	}
	if server.ULSpeed <= 0 && !via.refused.Load() {
		// A new client: the first one's upload tuner can outlive its upload by a
		// second, and would go on tuning this one.
		server.Context = t.newClient(via)
		server.Context.SetNThread(1)
		if err := upload(); err != nil {
			return err
		}
	}
	if server.ULSpeed <= 0 {
		return fmt.Errorf("no data could be uploaded to %s", server.Host)
	}
	return nil
}

// buildTestResult constructs the Result from server data.
func (t *Tester) buildTestResult(server *speedtest.Server, startTime time.Time) *Result {
	return &Result{
		Download:     server.DLSpeed.Mbps(),
		Upload:       server.ULSpeed.Mbps(),
		Latency:      float64(server.Latency.Milliseconds()),
		Server:       server.Name,
		Location:     fmt.Sprintf("%s, %s", server.Sponsor, server.Country),
		Host:         server.Host,
		Distance:     server.Distance,
		Timestamp:    time.Now(),
		TestDuration: time.Since(startTime).Seconds(),
	}
}

// RunTest performs a complete speedtest. When ctx ends it stops measuring and
// returns ctx.Err() at once.
func (t *Tester) RunTest(ctx context.Context) (*Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	t.mu.Lock()
	if t.status.Running {
		t.mu.Unlock()
		return nil, errors.New("test already in progress")
	}
	t.status.Running = true
	t.mu.Unlock()
	defer t.setRunning(false)

	result, err := t.measure(ctx)
	if err != nil {
		t.setCurrentSpeeds(0, 0)
		t.setStatus("idle", 0)
		return nil, err
	}

	t.setStatus("complete", progressComplete)
	t.mu.Lock()
	t.lastResult = result
	t.mu.Unlock()

	// Reset to idle after a moment, unless another run has started by then.
	// Fixes #864: Use time.AfterFunc instead of goroutine to allow GC if Tester is discarded
	time.AfterFunc(idleResetDelay, func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if t.status.Phase == "complete" {
			t.status.Phase = "idle"
			t.status.Progress = 0
		}
	})

	return result, nil
}

// measure runs the phases in order and builds their result.
func (t *Tester) measure(ctx context.Context) (*Result, error) {
	startTime := time.Now()

	t.setStatus("finding_server", progressFindingServer)
	via := &measureTransport{next: t.transport}
	var server *speedtest.Server
	if err := untilDone(ctx, func() error {
		var findErr error
		server, findErr = t.findTestServer(ctx, via)
		return findErr
	}); err != nil {
		return nil, err
	}

	t.setStatus("testing_latency", progressTestingLatency)
	if err := untilDone(ctx, func() error { return server.PingTestContext(ctx, nil) }); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("latency test failed: %w", err)
	}
	if err := t.runDownloadTest(ctx, server); err != nil {
		return nil, err
	}
	if err := t.runUploadTest(ctx, server, via); err != nil {
		return nil, err
	}
	return t.buildTestResult(server, startTime), nil
}
