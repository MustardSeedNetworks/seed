package checkers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/stopwatch"

	"github.com/MustardSeedNetworks/seed/internal/probe"
)

// defaultLTITimeout is the per-request timeout for LTI probes (mirrors
// the legacy LTITimeout constant in internal/api/handlers_industry_checks.go).
const defaultLTITimeout = 10 * time.Second

// ltiSuccessMin / ltiSuccessMax define the half-open status range that
// counts as success: [200, 400). LTI launch URLs frequently redirect, so
// all 3xx responses are intentionally included (legacy §185 comment).
const (
	ltiSuccessMin = 200
	ltiSuccessMax = 400
)

// LTIParams is the kind-specific params shape. Probe.Target is the LTI
// launch URL. TimeoutMs overrides the default 10 s.
type LTIParams struct {
	SignIn

	TimeoutMs int `json:"timeout_ms,omitempty"` // default 10000
}

// LTIChecker implements probe.Checker for Kind="lti". It issues an HTTP
// HEAD request to Probe.Target and reports success for any 2xx/3xx
// response, mirroring the legacy testLTIEndpoint behaviour.
type LTIChecker struct {
	doer  HTTPDoer
	open  SecretOpener
	clock func() time.Time
}

// NewLTIChecker returns an LTIChecker backed by the default production
// [http.Client]. The client is constructed per Run call so each probe gets
// isolated state (timeout, redirect chain).
func NewLTIChecker(open SecretOpener) *LTIChecker {
	return &LTIChecker{open: open, clock: time.Now}
}

// WithLTIDoer replaces the default per-request client; used by tests to
// inject a fake without needing a real network.
func (c *LTIChecker) WithLTIDoer(d HTTPDoer) *LTIChecker {
	c.doer = d
	return c
}

// Kind returns probe.KindLTI.
func (c *LTIChecker) Kind() string { return probe.KindLTI }

// RequiredCapabilities returns nil; LTI probes need no special hardware.
func (c *LTIChecker) RequiredCapabilities() []string { return nil }

// Run issues a HEAD request to Probe.Target and reports success when the
// response status falls in [200, 400). SSL validity is captured for
// https targets. Transport errors always fail.
func (c *LTIChecker) Run(ctx context.Context, p probe.Probe) probe.Result {
	params := ltiParseParams(p.Params)

	timeout := defaultLTITimeout
	if params.TimeoutMs > 0 {
		timeout = time.Duration(params.TimeoutMs) * time.Millisecond
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := checkAddress(http.NewRequestWithContext(reqCtx, http.MethodHead, p.Target, http.NoBody))
	if err != nil {
		return ltiFailure(p, c.clock().UTC(), 0, err.Error())
	}
	if signInErr := params.apply(req, c.open); signInErr != nil {
		return ltiFailure(p, c.clock().UTC(), 0, "authentication failed: "+signInErr.Error())
	}

	doer := c.doer
	if doer == nil {
		doer = &http.Client{Timeout: timeout, CheckRedirect: followRedirect}
	}

	start := stopwatch.Start()
	resp, err := doer.Do(req)
	latencyMs := milliseconds(start.Elapsed())
	if err != nil {
		return ltiFailure(p, c.clock().UTC(), latencyMs, requestError(err))
	}
	defer func() { _ = resp.Body.Close() }()

	// Capture SSL validity for https targets (non-https => sslValid stays false).
	sslValid := resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 &&
		strings.HasPrefix(p.Target, "https://")

	meta, _ := json.Marshal(map[string]any{
		"status_code": resp.StatusCode,
		"ssl_valid":   sslValid,
	})

	if resp.StatusCode < ltiSuccessMin || resp.StatusCode >= ltiSuccessMax {
		return probe.Result{
			ProbeID:   p.ID,
			ClientID:  p.ClientID,
			Kind:      p.Kind,
			Timestamp: c.clock().UTC(),
			Success:   false,
			LatencyMs: latencyMs,
			Error:     fmt.Sprintf("Unexpected status: %d", resp.StatusCode),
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

// ltiFailure builds a failure Result with no metadata.
func ltiFailure(p probe.Probe, ts time.Time, latencyMs float64, msg string) probe.Result {
	return probe.Result{
		ProbeID:   p.ID,
		ClientID:  p.ClientID,
		Kind:      p.Kind,
		Timestamp: ts,
		Success:   false,
		LatencyMs: latencyMs,
		Error:     msg,
	}
}

// ltiParseParams unmarshals the raw JSON params; returns zero-value on
// absent or malformed input.
func ltiParseParams(raw json.RawMessage) LTIParams {
	if len(raw) == 0 {
		return LTIParams{}
	}
	var p LTIParams
	_ = json.Unmarshal(raw, &p)
	return p
}
