package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/discovery/devices"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
)

// A path test the operator can fix is never a 500: a name that does not
// resolve is invalid input on the destination, no raw-socket privilege is
// permission denied with the platform's command, missing LLDP/CDP data is not
// found with the scan that fills it in.
func TestPathTraceFailures(t *testing.T) {
	t.Parallel()
	req := PathRequest{Source: "10.0.0.1", Destination: "10.0.0.9"}
	tests := []struct {
		name       string
		err        *apierr.Error
		wantCode   apierr.Code
		wantField  string
		wantInHint string
	}{
		{
			"traceroute without raw-socket privilege",
			l3TraceFailure("10.0.0.9", "listen ip4:icmp 0.0.0.0: socket: operation not permitted"),
			apierr.PermissionDenied, "", "",
		},
		{
			"traceroute with no route",
			l3TraceFailure("10.0.0.9", "sendto: no route to host"),
			apierr.Unreachable,
			"",
			"",
		},
		{
			"traceroute fails some other way", l3TraceFailure("10.0.0.9", "unexpected tracer state"),
			apierr.Internal, "", "request ID",
		},
		{
			"endpoint not discovered",
			l2TraceFailure(req, fmt.Errorf("destination 10.0.0.9: %w", discovery.ErrL2DeviceUnknown)),
			apierr.NotFound, "", "discovery scan with SNMP",
		},
		{
			"no LLDP/CDP neighbours",
			l2TraceFailure(req, fmt.Errorf("no first-hop switch: %w", discovery.ErrL2NoNeighbours)),
			apierr.NotFound, "", "LLDP/CDP",
		},
		{"no local address for self", l2TraceFailure(req, errNoLocalAddress), apierr.Precondition, "source", ""},
		{
			"device discovery not running", l2TraceFailure(req, errDeviceDiscoveryUnavailable),
			apierr.Unavailable, "", "restart the service",
		},
		{"switch walk timed out", l2TraceFailure(req, errors.New("walk timed out")), apierr.Unreachable, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if tt.err.Code != tt.wantCode {
				t.Fatalf("got %s, want %s: %v", tt.err.Code, tt.wantCode, tt.err)
			}
			if tt.err.Message == "" || tt.err.Hint == "" || !strings.Contains(tt.err.Hint, tt.wantInHint) {
				t.Errorf(
					"message %q hint %q, want both, the hint containing %q",
					tt.err.Message,
					tt.err.Hint,
					tt.wantInHint,
				)
			}
			if tt.err.Field != tt.wantField {
				t.Errorf("field = %q, want %q", tt.err.Field, tt.wantField)
			}
		})
	}
}

// The handler refuses a destination name that does not resolve before it
// traces anything, naming the field and what to do.
func TestHandlePathRefusesAnUnresolvableDestination(t *testing.T) {
	t.Parallel()
	s := &Server{}
	body, _ := json.Marshal(PathRequest{Source: "self", Destination: "no-such-host.invalid", Method: PathMethodL3})
	w := httptest.NewRecorder()
	i18n.Middleware()(http.HandlerFunc(s.handlePath)).
		ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/path", bytes.NewReader(body)))

	var resp apierr.Body
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusBadRequest || resp.Code != apierr.InvalidInput || resp.Field != "destination" ||
		!strings.Contains(resp.Message, "no-such-host.invalid") || resp.Hint == "" {
		t.Errorf("got %d %+v, want 400 invalid_input on destination naming the host, with a hint", w.Code, resp)
	}
}

// A discovery scan that fails says why: the engine not running, a scan
// already running, no raw-socket privilege; only an unrecognised fault is a
// 500, and that never carries the cause.
func TestEngineScanFailures(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		err      error
		wantCode apierr.Code
	}{
		{"engine not running", devices.ErrUnavailable, apierr.Unavailable},
		{"scan already running", devices.ErrScanInProgress, apierr.Conflict},
		{"no raw-socket privilege", errors.New("arp: socket: operation not permitted"), apierr.PermissionDenied},
		{"interface gone", errors.New("pcap: no such device exists"), apierr.InterfaceNotFound},
		{"unrecognised fault", errors.New("registry at /secret corrupt"), apierr.Internal},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w := httptest.NewRecorder()
			i18n.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				writeEngineScanError(w, r, "full scan", tt.err)
			})).ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/discovery/engine/full", http.NoBody))
			var body apierr.Body
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Code != tt.wantCode || w.Code != tt.wantCode.HTTPStatus() || body.Hint == "" {
				t.Fatalf("got %d %+v, want %s with a hint", w.Code, body, tt.wantCode)
			}
			if strings.Contains(body.Message+body.Hint, "/secret") {
				t.Errorf("the cause reached the client: %+v", body)
			}
		})
	}
}
