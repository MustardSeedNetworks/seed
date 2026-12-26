package checkers

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/stopwatch"

	"github.com/MustardSeedNetworks/seed/internal/probe"
)

// defaultHTTPTimeout is the default request timeout.
const defaultHTTPTimeout = 10 * time.Second

// maxResponseBodyBytes caps how much of the response body the
// checker reads when matching body patterns. 1 MiB is generous.
const maxResponseBodyBytes = 1 << 20

// microsPerMilli converts microseconds to milliseconds.
const microsPerMilli = 1000.0

// milliseconds keeps the fraction: an answer from the same network often takes less
// than one millisecond.
func milliseconds(d time.Duration) float64 { return float64(d.Microseconds()) / microsPerMilli }

// HTTPParams is the kind-specific params shape. Probe.Target is
// the URL (host[:port]/path); Params.Method defaults to GET.
// BodyMatch enables a substring check on the response body.
type HTTPParams struct {
	SignIn

	Method             string            `json:"method,omitempty"`               // default GET
	Headers            map[string]string `json:"headers,omitempty"`              // optional request headers
	ExpectStatus       []int             `json:"expect_status,omitempty"`        // empty = "any 2xx"
	BodyMatch          string            `json:"body_match,omitempty"`           // optional substring assertion
	FollowRedirects    bool              `json:"follow_redirects,omitempty"`     // default false
	TimeoutMs          int               `json:"timeout_ms,omitempty"`           // default 10000
	InsecureSkipVerify bool              `json:"insecure_skip_verify,omitempty"` // tls cert verification (https only)
}

// HTTPDoer is the test seam — [http.Client] implements it.
type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

// HTTPChecker implements probe.Checker for Kind="http" (and "https"
// — same checker registered under both kinds, scheme comes from
// Probe.Target).
type HTTPChecker struct {
	kind  string
	doer  HTTPDoer
	open  SecretOpener
	clock func() time.Time
}

// NewHTTPChecker returns an HTTPChecker for kind="http". The
// production doer is created per-Run from the params (timeout,
// follow-redirects, TLS) so each probe gets isolated client state.
func NewHTTPChecker(open SecretOpener) *HTTPChecker {
	return &HTTPChecker{kind: probe.KindHTTP, open: open, clock: time.Now}
}

// NewHTTPSChecker returns an HTTPChecker for kind="https" — same
// implementation, different Kind reported.
func NewHTTPSChecker(open SecretOpener) *HTTPChecker {
	return &HTTPChecker{kind: probe.KindHTTPS, open: open, clock: time.Now}
}

// WithHTTPDoer overrides the default per-request client construction;
// used by tests to inject a fake.
func (c *HTTPChecker) WithHTTPDoer(d HTTPDoer) *HTTPChecker {
	c.doer = d
	return c
}

// Kind returns the configured kind ("http" or "https").
func (c *HTTPChecker) Kind() string { return c.kind }

// RequiredCapabilities returns nil.
func (c *HTTPChecker) RequiredCapabilities() []string { return nil }

// Run executes the HTTP probe. Returns Success=true when the
// response status matches ExpectStatus (or 2xx if not specified)
// AND, when BodyMatch is set, the body contains that substring.
func (c *HTTPChecker) Run(ctx context.Context, p probe.Probe) probe.Result {
	params := parseHTTPParams(p.Params)

	timeout := defaultHTTPTimeout
	if params.TimeoutMs > 0 {
		timeout = time.Duration(params.TimeoutMs) * time.Millisecond
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	method := strings.ToUpper(params.Method)
	if method == "" {
		method = http.MethodGet
	}

	tr := &httpTrace{}
	traceCtx := httptrace.WithClientTrace(reqCtx, tr.clientTrace())
	req, err := checkAddress(http.NewRequestWithContext(traceCtx, method, p.Target, http.NoBody))
	if err != nil {
		return c.failResult(p, 0, err.Error())
	}
	for k, v := range params.Headers {
		req.Header.Set(k, v)
	}
	if signInErr := params.apply(req, c.open); signInErr != nil {
		return c.failResult(p, 0, "authentication failed: "+signInErr.Error())
	}

	doer := c.doer
	if doer == nil {
		doer = buildHTTPClient(timeout, params)
	}

	tr.began = stopwatch.Start()
	resp, err := doer.Do(req)
	latencyMs := milliseconds(tr.began.Elapsed())
	if err != nil {
		return c.failResult(p, latencyMs, requestError(err))
	}
	defer func() { _ = resp.Body.Close() }()

	statusOK := matchExpectedStatus(resp.StatusCode, params.ExpectStatus)
	bodyOK := true
	if params.BodyMatch != "" {
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodyBytes))
		if readErr != nil {
			return c.failResult(p, latencyMs, "read body: "+requestError(readErr))
		}
		bodyOK = strings.Contains(string(body), params.BodyMatch)
	}

	metaMap := map[string]any{
		"status_code":  resp.StatusCode,
		"content_type": resp.Header.Get("Content-Type"),
		"body_match":   params.BodyMatch != "" && bodyOK,
	}
	if timings := tr.timings(); len(timings) > 0 {
		metaMap["timings_ms"] = timings
	}
	if cert, ok := certInfoFromResponse(resp, req.URL.Hostname()); ok {
		metaMap["tls"] = cert
	}
	meta, _ := json.Marshal(metaMap)

	if !statusOK || !bodyOK {
		errMsg := fmt.Sprintf("status %d", resp.StatusCode)
		if !bodyOK {
			errMsg += "; the expected text is not on the page"
		}
		return probe.Result{
			ProbeID:   p.ID,
			ClientID:  p.ClientID,
			Kind:      p.Kind,
			Timestamp: c.clock().UTC(),
			Success:   false,
			LatencyMs: latencyMs,
			Error:     errMsg,
			Metadata:  meta,
		}
	}

	return probe.Result{
		ProbeID:   p.ID,
		ClientID:  p.ClientID,
		Kind:      p.Kind,
		Timestamp: c.clock().UTC(),
		Success:   true,
		LatencyMs: latencyMs,
		Metadata:  meta,
	}
}

// failResult builds a failure Result with the given message.
func (c *HTTPChecker) failResult(p probe.Probe, latencyMs float64, msg string) probe.Result {
	return probe.Result{
		ProbeID:   p.ID,
		ClientID:  p.ClientID,
		Kind:      p.Kind,
		Timestamp: c.clock().UTC(),
		Success:   false,
		LatencyMs: latencyMs,
		Error:     msg,
	}
}

// minSuccessfulStatus is the lower bound for an implicit
// 2xx-default match.
const minSuccessfulStatus = 200

// maxSuccessfulStatus is the (exclusive) upper bound.
const maxSuccessfulStatus = 300

// matchExpectedStatus returns true when actual matches one of the
// expected codes. Empty expected means "any 2xx response".
func matchExpectedStatus(actual int, expected []int) bool {
	if len(expected) == 0 {
		return actual >= minSuccessfulStatus && actual < maxSuccessfulStatus
	}
	return slices.Contains(expected, actual)
}

func parseHTTPParams(raw json.RawMessage) HTTPParams {
	if len(raw) == 0 {
		return HTTPParams{}
	}
	var p HTTPParams
	_ = json.Unmarshal(raw, &p)
	return p
}

// buildHTTPClient constructs a per-probe [http.Client] honoring the
// params' timeout + follow-redirects + TLS-insecure flags. Returned
// as an HTTPDoer for the checker's purposes.
func buildHTTPClient(timeout time.Duration, params HTTPParams) HTTPDoer {
	transport, _ := http.DefaultTransport.(*http.Transport)
	transport = transport.Clone()
	if params.InsecureSkipVerify {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // operator-opt-in
	}

	client := &http.Client{
		Timeout:       timeout,
		Transport:     transport,
		CheckRedirect: followRedirect,
	}
	if !params.FollowRedirects {
		client.CheckRedirect = func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}
	return client
}

// httpTrace records the connection-phase timestamps captured by an
// [httptrace.ClientTrace] during a single request, so the checker can
// publish a DNS/TCP/TLS/TTFB latency breakdown — the per-phase timing
// the legacy /run surfaced on the health-check card (ADR-0027 P3a).
//
// The hooks run on the dialer's goroutines, not the caller's: when a host has
// both A and AAAA records Go dials one address family per goroutine and both
// call ConnectStart and ConnectDone, the loser's ConnectDone arriving with a
// cancellation error after the winner connected (#2630). mu guards every
// field.
type httpTrace struct {
	// began is when the request was sent. The others are the time since, 0 for
	// what did not happen.
	began stopwatch.Watch

	mu                  sync.Mutex
	dnsStart, dnsDone   time.Duration
	connStart, connDone time.Duration
	tlsStart, tlsDone   time.Duration
	firstByte           time.Duration
}

// stamp sets *field to now under the lock.
func (h *httpTrace) stamp(field *time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	*field = h.began.Elapsed()
}

// clientTrace returns the trace whose hooks stamp the phase timestamps.
// Connection reuse means DNS/connect/TLS hooks may not fire; the timings
// helper emits only the phases that were actually measured. The tcp phase
// runs from the first dial to the first dial that connected, so a parallel
// dial's later failure cannot stretch it.
func (h *httpTrace) clientTrace() *httptrace.ClientTrace {
	return &httptrace.ClientTrace{
		DNSStart: func(httptrace.DNSStartInfo) { h.stamp(&h.dnsStart) },
		DNSDone:  func(httptrace.DNSDoneInfo) { h.stamp(&h.dnsDone) },
		ConnectStart: func(_, _ string) {
			h.mu.Lock()
			defer h.mu.Unlock()
			if h.connStart == 0 {
				h.connStart = h.began.Elapsed()
			}
		},
		ConnectDone: func(_, _ string, err error) {
			h.mu.Lock()
			defer h.mu.Unlock()
			if err == nil && h.connDone == 0 {
				h.connDone = h.began.Elapsed()
			}
		},
		TLSHandshakeStart:    func() { h.stamp(&h.tlsStart) },
		TLSHandshakeDone:     func(tls.ConnectionState, error) { h.stamp(&h.tlsDone) },
		GotFirstResponseByte: func() { h.stamp(&h.firstByte) },
	}
}

// timings returns the measured per-phase durations in milliseconds.
// Phases that did not fire (e.g. TLS on a plain-HTTP request, or any phase
// on a reused connection) are omitted rather than reported as zero.
func (h *httpTrace) timings() map[string]float64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	m := map[string]float64{}
	add := func(key string, from, to time.Duration) {
		if from > 0 && to > from {
			m[key] = milliseconds(to - from)
		}
	}
	add("dns", h.dnsStart, h.dnsDone)
	add("tcp", h.connStart, h.connDone)
	add("tls", h.tlsStart, h.tlsDone)
	if h.firstByte > 0 {
		m["ttfb"] = milliseconds(h.firstByte)
	}
	return m
}

// certInfoFromResponse extracts the leaf-certificate summary from a TLS
// response, reusing the same shape the TLS checker publishes so a single
// cert-extraction path serves both kinds. Returns ok=false for plain HTTP.
func certInfoFromResponse(resp *http.Response, sni string) (TLSCertInfo, bool) {
	if resp.TLS == nil || len(resp.TLS.PeerCertificates) == 0 {
		return TLSCertInfo{}, false
	}
	return extractCertInfo(TLSConnState{
		PeerCertificates: resp.TLS.PeerCertificates,
		Version:          resp.TLS.Version,
	}, sni), true
}
