// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/deviceconfig"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/autotest"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/netif"
	"github.com/MustardSeedNetworks/seed/internal/network/ipconfig"
	"github.com/MustardSeedNetworks/seed/internal/profiles/catalog"
	"github.com/MustardSeedNetworks/seed/internal/validation"
)

type opsWantErr struct {
	status int
	code   apierr.Code
	field  string
}

func requireOpsActionable(t *testing.T, w *httptest.ResponseRecorder, want opsWantErr) {
	t.Helper()
	if w.Code != want.status {
		t.Fatalf("status = %d, want %d; body=%s", w.Code, want.status, w.Body.String())
	}
	var b apierr.Body
	if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
		t.Fatalf("body is not an apierr.Body: %v; body=%s", err, w.Body.String())
	}
	if b.Code != want.code {
		t.Errorf("code = %q, want %q", b.Code, want.code)
	}
	if b.Message == "" {
		t.Error("message is empty")
	}
	if b.Hint == "" {
		t.Error("hint is empty: the operator is told nothing about the next step")
	}
	if b.Field != want.field {
		t.Errorf("field = %q, want %q", b.Field, want.field)
	}
}

func TestProfileErrorMapping(t *testing.T) {
	s := &Server{}
	tests := []struct {
		name string
		fn   func(http.ResponseWriter, *http.Request, error)
		err  error
		want opsWantErr
	}{
		{
			"lookup not found",
			s.sendProfileLookupError,
			catalog.ErrNotFound,
			opsWantErr{http.StatusNotFound, apierr.NotFound, ""},
		},
		{
			"lookup fault",
			s.sendProfileLookupError,
			errors.New("disk"),
			opsWantErr{http.StatusInternalServerError, apierr.Internal, ""},
		},
		{
			"update not found",
			s.sendProfileUpdateError,
			catalog.ErrNotFound,
			opsWantErr{http.StatusNotFound, apierr.NotFound, ""},
		},
		{
			"update name exists",
			s.sendProfileUpdateError,
			catalog.ErrNameExists,
			opsWantErr{http.StatusConflict, apierr.Conflict, ""},
		},
		{
			"update stale",
			s.sendProfileUpdateError,
			catalog.ErrConflict,
			opsWantErr{http.StatusUnprocessableEntity, apierr.Precondition, ""},
		},
		{
			"update fault",
			s.sendProfileUpdateError,
			errors.New("disk"),
			opsWantErr{http.StatusInternalServerError, apierr.Internal, ""},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			tc.fn(w, httptest.NewRequest(http.MethodGet, "/", http.NoBody), tc.err)
			requireOpsActionable(t, w, tc.want)
		})
	}
}

func TestIPApplyErrorMapping(t *testing.T) {
	s := &Server{}
	tests := []struct {
		name string
		err  error
		want opsWantErr
	}{
		{"bad mode", ipconfig.ErrInvalidMode, opsWantErr{http.StatusBadRequest, apierr.InvalidInput, "mode"}},
		{
			"bad config",
			errors.Join(ipconfig.ErrInvalidConfig, errors.New("address is not an IPv4 address")),
			opsWantErr{http.StatusBadRequest, apierr.InvalidInput, ""},
		},
		{
			"present settings unreadable",
			&ipconfig.UnreadableError{Cause: errors.New("read the routing table: access denied")},
			opsWantErr{http.StatusUnprocessableEntity, apierr.Precondition, ""},
		},
		{
			"no link",
			errors.Join(ipconfig.ErrDHCPConfig, ipconfig.ErrNoLink),
			opsWantErr{http.StatusUnprocessableEntity, apierr.Precondition, ""},
		},
		{
			"not possible",
			errors.Join(ipconfig.ErrDHCPConfig, ipconfig.ErrNotPossible),
			opsWantErr{http.StatusUnprocessableEntity, apierr.Precondition, ""},
		},
		{"static fault", ipconfig.ErrStaticConfig, opsWantErr{http.StatusInternalServerError, apierr.Internal, ""}},
		{"dhcp fault", ipconfig.ErrDHCPConfig, opsWantErr{http.StatusInternalServerError, apierr.Internal, ""}},
		{"save fault", ipconfig.ErrSave, opsWantErr{http.StatusInternalServerError, apierr.Internal, ""}},
		{"refresh fault", ipconfig.ErrRefresh, opsWantErr{http.StatusInternalServerError, apierr.Internal, ""}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPut, "/", http.NoBody)
			w := httptest.NewRecorder()
			s.writeIPApplyError(w, r, i18n.FromRequest(r), tc.err)
			requireOpsActionable(t, w, tc.want)
		})
	}
}

func TestAutotestResultErrorMapping(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want opsWantErr
	}{
		{"missing", autotest.ErrNotFound, opsWantErr{http.StatusNotFound, apierr.NotFound, ""}},
		{"duplicate", autotest.ErrExists, opsWantErr{http.StatusConflict, apierr.Conflict, ""}},
		{"no database", autotest.ErrUnavailable, opsWantErr{http.StatusServiceUnavailable, apierr.Unavailable, ""}},
		{"fault", errors.New("disk"), opsWantErr{http.StatusInternalServerError, apierr.Internal, ""}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			writeAutotestResultError(w, httptest.NewRequest(http.MethodGet, "/", http.NoBody), tc.err)
			requireOpsActionable(t, w, tc.want)
		})
	}
}

func TestDeviceImageErrorMapping(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want opsWantErr
	}{
		{"too large", &http.MaxBytesError{Limit: 1}, opsWantErr{http.StatusBadRequest, apierr.InvalidInput, ""}},
		{"duplicate", deviceconfig.ErrImageExists, opsWantErr{http.StatusConflict, apierr.Conflict, ""}},
		{
			"hash mismatch",
			deviceconfig.ImageHashMismatchError{Digest: "sha-256"},
			opsWantErr{http.StatusBadRequest, apierr.InvalidInput, ""},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			writeDeviceImageError(w, httptest.NewRequest(http.MethodPost, "/", http.NoBody), tc.err)
			requireOpsActionable(t, w, tc.want)
		})
	}
}

func TestDashboardErrorMapping(t *testing.T) {
	s := &Server{}
	tests := []struct {
		name string
		err  error
		want opsWantErr
	}{
		{"bad layout", users.ErrInvalidDashboard, opsWantErr{http.StatusBadRequest, apierr.InvalidInput, "widgets"}},
		{"no database", users.ErrUnavailable, opsWantErr{http.StatusServiceUnavailable, apierr.Unavailable, ""}},
		{"deleted account", users.ErrUserNotFound, opsWantErr{http.StatusUnauthorized, apierr.Unauthenticated, ""}},
		{"fault", errors.New("disk"), opsWantErr{http.StatusInternalServerError, apierr.Internal, ""}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			s.sendDashboardError(
				w,
				httptest.NewRequest(http.MethodGet, "/", http.NoBody),
				tc.err,
				"Failed to read your dashboard",
			)
			requireOpsActionable(t, w, tc.want)
		})
	}
}

func TestInternalFaultHelpers(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
	for name, fn := range map[string]func(http.ResponseWriter, *http.Request, error){
		"lifecycle":      lifecycleFailed,
		"flows":          flowReadFailed,
		"flow signature": appSignaturesFailed,
	} {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			fn(w, r, errors.New("disk"))
			requireOpsActionable(t, w, opsWantErr{http.StatusInternalServerError, apierr.Internal, ""})
		})
	}
}

// An interface that is gone and text that is no name are different mistakes.
func TestInterfaceNameErrors(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", http.NoBody)
	missing := interfaceNameErr(r, fmt.Errorf("vlan: %w", validation.ErrInterfaceNotFound), "interface")
	invalid := interfaceNameErr(r, validation.ValidateInterface("a\"b"), "name")
	unread := interfaceNameErr(r, fmt.Errorf("%w: denied", validation.ErrInterfacesUnreadable), "interface")
	if unread.Code != apierr.Internal || unread.Field != "" {
		t.Errorf("interfaces that cannot be read = %+v", unread)
	}
	if missing.Code != apierr.InterfaceNotFound || missing.Field != "interface" {
		t.Errorf("missing interface = %+v", missing)
	}
	if invalid.Code != apierr.InvalidInput || invalid.Field != "name" {
		t.Errorf("invalid name = %+v", invalid)
	}
}

type failingHardware struct {
	recordingHardware

	err error
}

func (h *failingHardware) ConfigureStaticIP(string, ipconfig.StaticIP) error { return h.err }
func (h *failingHardware) ConfigureDHCP(string) error                        { return h.err }

// The answer to a change that failed says whether the earlier settings are back.
func TestAFailedIPChangeSaysWhatBecameOfTheInterface(t *testing.T) {
	for _, tc := range []struct {
		outcome      error
		language, in string
	}{
		{ipconfig.ErrPutBack, "en", "The earlier settings are back."},
		{ipconfig.ErrPutBack, "es", "Se ha restaurado la configuración anterior."},
		{ipconfig.ErrAddressPutBack, "en", "If this interface used DHCP, switch it back to DHCP"},
		{ipconfig.ErrAddressPutBack, "es", "Si esta interfaz usaba DHCP"},
		{ipconfig.ErrNotPutBack, "en", "may now have other settings than before"},
		{ipconfig.ErrNotPutBack, "es", "una configuración distinta de la anterior"},
	} {
		for _, cause := range []error{errors.New("netsh set address: exit status 1"), os.ErrPermission} {
			for _, mode := range []string{ipconfig.ModeDHCP, ipconfig.ModeStatic} {
				s := &Server{
					netMgr: netif.NewMockManager(netif.DefaultMockConfig()),
					networkIP: ipconfig.NewService(
						&failingHardware{err: fmt.Errorf("%w: %w", tc.outcome, cause)}, noSettings{}),
				}
				r := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(`{"mode":"`+mode+`"}`))
				r.Header.Set("Accept-Language", tc.language)
				w := httptest.NewRecorder()
				i18n.Middleware()(http.HandlerFunc(s.handleIPSettings)).ServeHTTP(w, r)
				if w.Code < http.StatusBadRequest || !strings.Contains(w.Body.String(), tc.in) {
					t.Errorf("%v, %v, %s, %s: %d %s", tc.outcome, cause, mode, tc.language, w.Code, w.Body)
				}
			}
		}
	}
}

type recordingHardware struct{ writes []string }

func (h *recordingHardware) ConfigureStaticIP(iface string, _ ipconfig.StaticIP) error {
	h.writes = append(h.writes, iface)
	return nil
}

func (h *recordingHardware) ConfigureDHCP(iface string) error {
	h.writes = append(h.writes, iface)
	return nil
}

func (h *recordingHardware) SetMTU(iface string, _ int) error {
	h.writes = append(h.writes, iface)
	return nil
}
func (*recordingHardware) CurrentInterface() string { return "eth0" }
func (*recordingHardware) RefreshInterfaces() error { return nil }

type noSettings struct{}

func (noSettings) IPSettings() ipconfig.Settings         { return ipconfig.Settings{} }
func (noSettings) PersistStatic(ipconfig.StaticIP) error { return nil }
func (noSettings) PersistDHCP() error                    { return nil }

// A change for a name that is wrong is refused, not made to the current interface.
func TestAChangeNeverGoesToAnotherInterface(t *testing.T) {
	const bad = "not a\"name"
	hardware := &recordingHardware{}
	s := &Server{
		netMgr:    netif.NewMockManager(netif.DefaultMockConfig()),
		networkIP: ipconfig.NewService(hardware, noSettings{}),
	}
	renew := func(_ context.Context, iface string) error {
		hardware.writes = append(hardware.writes, iface)
		return nil
	}
	s.renewSupportedFn, s.renewLeaseFn = func() bool { return true }, renew
	inBody, err := json.Marshal(map[string]any{"interface": bad, "mtu": 1400})
	if err != nil {
		t.Fatal(err)
	}
	vlan, err := json.Marshal(map[string]any{"interface": bad, "vlanId": 10})
	if err != nil {
		t.Fatal(err)
	}
	onlyInterface, err := json.Marshal(map[string]string{"interface": bad})
	if err != nil {
		t.Fatal(err)
	}
	changes := []struct {
		name, method, query, body string
		handler                   http.HandlerFunc
	}{
		{"address", http.MethodPut, "?interface=" + url.QueryEscape(bad), `{"mode":"dhcp"}`, s.handleIPSettings},
		{"MTU", http.MethodPost, "", string(inBody), s.handleSetMTU},
		{"DHCP renewal", http.MethodPost, "", string(onlyInterface), s.handleRenewDHCPLease},
		{"new VLAN", http.MethodPost, "", string(vlan), s.handleVLANInterface},
		{"removed VLAN", http.MethodDelete, "", string(vlan), s.handleVLANInterface},
	}
	for _, change := range changes {
		r := httptest.NewRequest(change.method, "/"+change.query, strings.NewReader(change.body))
		w := httptest.NewRecorder()
		change.handler(w, r)
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400: %s", change.name, w.Code, w.Body.String())
		}
	}
	if len(hardware.writes) != 0 {
		t.Errorf("changed %q", hardware.writes)
	}
}
