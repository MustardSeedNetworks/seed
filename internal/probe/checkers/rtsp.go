package checkers

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/stopwatch"

	"github.com/MustardSeedNetworks/seed/internal/probe"
)

// defaultRTSPTimeout is the per-attempt RTSP probe timeout.
const defaultRTSPTimeout = 5 * time.Second

// defaultRTSPPort is the default port for rtsp:// when the URL
// omits one.
const defaultRTSPPort = "554"

// RTSPParams is the kind-specific params shape.
type RTSPParams struct {
	TimeoutMs int `json:"timeout_ms,omitempty"`
}

// RTSPChecker implements probe.Checker for Kind="rtsp". Sends an
// OPTIONS request over TCP and checks for a 200 OK response. The
// existing internal/api/health_checks_rtsp.go uses the same
// approach.
type RTSPChecker struct {
	dialer PingDialer
}

// NewRTSPChecker returns an RTSPChecker wired to a real dialer.
func NewRTSPChecker() *RTSPChecker {
	return &RTSPChecker{dialer: realPingDialer{}}
}

// WithRTSPDialer swaps the dialer for tests.
func (c *RTSPChecker) WithRTSPDialer(d PingDialer) *RTSPChecker {
	c.dialer = d
	return c
}

// Kind returns probe.KindRTSP.
func (c *RTSPChecker) Kind() string { return probe.KindRTSP }

// RequiredCapabilities returns nil.
func (c *RTSPChecker) RequiredCapabilities() []string { return nil }

// Run probes Probe.Target with an RTSP OPTIONS request. Target
// may be "host[:port]" or a full "rtsp://host[:port]/path" URL;
// path defaults to "*" if not provided.
func (c *RTSPChecker) Run(ctx context.Context, p probe.Probe) probe.Result {
	params := parseRTSPParams(p.Params)

	timeout := defaultRTSPTimeout
	if params.TimeoutMs > 0 {
		timeout = time.Duration(params.TimeoutMs) * time.Millisecond
	}
	dialCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	addr, path, ok := parseRTSPTarget(p.Target)
	if !ok {
		return probe.Result{
			ProbeID: p.ID, ClientID: p.ClientID, Kind: p.Kind,
			Timestamp: time.Now().UTC(), Success: false,
			Error: errAddress.Error(),
		}
	}

	start := stopwatch.Start()
	conn, err := c.dialer.Dial(dialCtx, "tcp", addr)
	if err != nil {
		return probe.Result{
			ProbeID:   p.ID,
			ClientID:  p.ClientID,
			Kind:      p.Kind,
			Timestamp: time.Now().UTC(),
			Success:   false,
			LatencyMs: milliseconds(start.Elapsed()),
			Error:     err.Error(),
		}
	}
	defer func() { _ = conn.Close() }()

	deadline := time.Now().Add(timeout)
	if setErr := conn.SetDeadline(deadline); setErr != nil {
		return probe.Result{
			ProbeID: p.ID, ClientID: p.ClientID, Kind: p.Kind,
			Timestamp: time.Now().UTC(), Success: false,
			Error: "set deadline: " + setErr.Error(),
		}
	}

	req := fmt.Sprintf("OPTIONS %s RTSP/1.0\r\nCSeq: 1\r\nUser-Agent: seed-probe\r\n\r\n", path)
	if _, writeErr := conn.Write([]byte(req)); writeErr != nil {
		return probe.Result{
			ProbeID: p.ID, ClientID: p.ClientID, Kind: p.Kind,
			Timestamp: time.Now().UTC(), Success: false,
			LatencyMs: milliseconds(start.Elapsed()),
			Error:     "write OPTIONS: " + writeErr.Error(),
		}
	}

	reader := bufio.NewReader(conn)
	statusLine, readErr := reader.ReadString('\n')
	latencyMs := milliseconds(start.Elapsed())
	if readErr != nil {
		return probe.Result{
			ProbeID: p.ID, ClientID: p.ClientID, Kind: p.Kind,
			Timestamp: time.Now().UTC(), Success: false,
			LatencyMs: latencyMs,
			Error:     "read response: " + readErr.Error(),
		}
	}

	statusLine = strings.TrimSpace(statusLine)
	const statusLineFields = 3
	parts := strings.SplitN(statusLine, " ", statusLineFields)
	status := 0
	if len(parts) >= 2 && parts[0] == "RTSP/1.0" {
		status, _ = strconv.Atoi(parts[1])
	}

	meta, _ := json.Marshal(map[string]any{
		"status_code": status,
		metaKeyAddr:   addr,
	})

	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		answer := "the server did not answer in RTSP"
		if status != 0 {
			answer = fmt.Sprintf("unexpected RTSP status: %d", status)
		}
		return probe.Result{
			ProbeID: p.ID, ClientID: p.ClientID, Kind: p.Kind,
			Timestamp: time.Now().UTC(), Success: false,
			LatencyMs: latencyMs,
			Error:     answer,
			Metadata:  meta,
		}
	}

	return probe.Result{
		ProbeID:   p.ID,
		ClientID:  p.ClientID,
		Kind:      p.Kind,
		Timestamp: time.Now().UTC(),
		Success:   true,
		LatencyMs: latencyMs,
		Metadata:  meta,
	}
}

// parseRTSPTarget returns (host:port, path) for the OPTIONS request.
// Accepts "host", "host:port", or a full rtsp:// URL. ok is false for a URL that
// cannot be read.
func parseRTSPTarget(target string) (string, string, bool) {
	if strings.Contains(target, "://") {
		return parseRTSPURL(target)
	}
	host := target
	if !strings.Contains(host, ":") {
		host += ":" + defaultRTSPPort
	}
	return host, "*", true
}

// parseRTSPURL decomposes a full rtsp:// URL. Returns ok=false on
// parse failure.
func parseRTSPURL(target string) (string, string, bool) {
	u, err := url.Parse(target)
	if err != nil || u.Scheme != "rtsp" || u.Hostname() == "" {
		return "", "", false
	}
	host := u.Host
	if !strings.Contains(host, ":") {
		host += ":" + defaultRTSPPort
	}
	path := u.RequestURI()
	if path == "" || path == "/" {
		path = "*"
	}
	return host, path, true
}

func parseRTSPParams(raw json.RawMessage) RTSPParams {
	if len(raw) == 0 {
		return RTSPParams{}
	}
	var p RTSPParams
	_ = json.Unmarshal(raw, &p)
	return p
}
