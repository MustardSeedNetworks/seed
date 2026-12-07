package api

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/i18n"
)

// writeErrFor serves err through the i18n middleware, as a routed handler
// would, and decodes what the operator receives.
func writeErrFor(t *testing.T, build func(r *http.Request) error) (int, apierr.Body) {
	t.Helper()
	w := httptest.NewRecorder()
	i18n.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, r, build(r))
	})).ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/x", http.NoBody))
	var body apierr.Body
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %q: %v", w.Body.String(), err)
	}
	return w.Code, body
}

// Each helper writes the fleet shape with the status its code maps to, a
// message, a next step and a request ID; the cause never reaches the client.
func TestErrorHelpers(t *testing.T) {
	t.Parallel()
	const secret = "/var/lib/seed/secret-internal-path"
	tests := []struct {
		name        string
		build       func(r *http.Request) error
		wantStatus  int
		wantCode    apierr.Code
		wantMessage string
		wantHint    string
	}{
		{
			name:        "plain error is an internal fault with a generic message",
			build:       func(*http.Request) error { return errors.New("boom at " + secret) },
			wantStatus:  http.StatusInternalServerError,
			wantCode:    apierr.Internal,
			wantMessage: "The action failed on an internal fault.",
			wantHint:    "request_id=",
		},
		{
			name: "internalErr names what failed",
			build: func(r *http.Request) error {
				return internalErr(r, errors.New("sqlite: "+secret), "errors.settings.profileSaveFailed")
			},
			wantStatus:  http.StatusInternalServerError,
			wantCode:    apierr.Internal,
			wantMessage: "The settings were saved, but could not be copied to the active profile.",
			wantHint:    "request ID",
		},
		{
			name: "osErr: no raw-socket privilege",
			build: func(r *http.Request) error {
				return osErr(r, errors.New("listen ip4:icmp 0.0.0.0: socket: operation not permitted"),
					"errors.network.refreshFailed")
			},
			wantStatus:  http.StatusForbidden,
			wantCode:    apierr.PermissionDenied,
			wantMessage: "The service does not have the privilege to open the network interface.",
		},
		{
			name: "osErr: a path it cannot write names the path",
			build: func(r *http.Request) error {
				return osErr(r, &fs.PathError{Op: "open", Path: "/etc/seed/seed.json", Err: fs.ErrPermission},
					"errors.settings.saveFailed")
			},
			wantStatus:  http.StatusForbidden,
			wantCode:    apierr.PermissionDenied,
			wantMessage: "The service cannot access /etc/seed/seed.json: permission denied.",
			wantHint:    "/etc/seed/seed.json",
		},
		{
			name: "osErr: interface gone",
			build: func(r *http.Request) error {
				return osErr(r, errors.New("route ip+net: no such network interface"), "errors.network.refreshFailed")
			},
			wantStatus:  http.StatusNotFound,
			wantCode:    apierr.InterfaceNotFound,
			wantMessage: "The network interface does not exist on this host.",
		},
		{
			name: "osErr: address in use",
			build: func(r *http.Request) error {
				return osErr(
					r,
					errors.New("listen udp :69: bind: address already in use"),
					"errors.network.refreshFailed",
				)
			},
			wantStatus: http.StatusConflict,
			wantCode:   apierr.AddressConflict,
		},
		{
			name: "osErr: no route",
			build: func(r *http.Request) error {
				return osErr(r, errors.New("connect: no route to host"), "errors.network.refreshFailed")
			},
			wantStatus: http.StatusBadGateway,
			wantCode:   apierr.Unreachable,
		},
		{
			name: "osErr: an unrecognised cause falls back to internalErr",
			build: func(r *http.Request) error {
				return osErr(r, errors.New("strange: "+secret), "errors.network.refreshFailed")
			},
			wantStatus:  http.StatusInternalServerError,
			wantCode:    apierr.Internal,
			wantMessage: "Seed could not read this host's network interfaces.",
		},
		{
			name: "localErr renders message and hint keys",
			build: func(r *http.Request) error {
				return localErr(r, apierr.Precondition, "errors.settings.conflict", "errors.settings.conflictHint")
			},
			wantStatus:  http.StatusUnprocessableEntity,
			wantCode:    apierr.Precondition,
			wantMessage: "Another user changed these settings after you loaded them.",
			wantHint:    "Reload the settings",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			status, body := writeErrFor(t, tt.build)
			if status != tt.wantStatus || body.Code != tt.wantCode {
				t.Fatalf("got %d %s, want %d %s (%+v)", status, body.Code, tt.wantStatus, tt.wantCode, body)
			}
			if tt.wantMessage != "" && body.Message != tt.wantMessage {
				t.Errorf("message = %q, want %q", body.Message, tt.wantMessage)
			}
			if body.Hint == "" || !strings.Contains(body.Hint, tt.wantHint) {
				t.Errorf("hint = %q, want it to contain %q", body.Hint, tt.wantHint)
			}
			if body.RequestID == "" {
				t.Error("no request ID to quote")
			}
			if strings.Contains(body.Message+body.Hint, secret) {
				t.Errorf("the cause reached the client: %+v", body)
			}
		})
	}
}

// A method a multi-method handler does not serve answers as the Registrar's
// method gate does.
func TestWriteMethodNotAllowed(t *testing.T) {
	t.Parallel()
	w := httptest.NewRecorder()
	i18n.Middleware()(http.HandlerFunc(writeMethodNotAllowed)).
		ServeHTTP(w, httptest.NewRequest(http.MethodPatch, "/api/v1/x", http.NoBody))
	var body apierr.Body
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusMethodNotAllowed || body.Code != apierr.InvalidInput || body.Hint == "" {
		t.Errorf("got %d %+v, want 405 invalid_input with a hint", w.Code, body)
	}
}
