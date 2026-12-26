// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/deviceconfig"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/autotest"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/ifaddress"
	"github.com/MustardSeedNetworks/seed/internal/netif"
	"github.com/MustardSeedNetworks/seed/internal/network/ipconfig"
	"github.com/MustardSeedNetworks/seed/internal/profiles/catalog"
	"github.com/MustardSeedNetworks/seed/internal/validation"
	"github.com/MustardSeedNetworks/seed/internal/wifi"
	"github.com/MustardSeedNetworks/seed/internal/wifi/troubleshooting"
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
		{ifaddress.ErrNoManager, "en", "Neither systemd-networkd nor NetworkManager runs this interface"},
		{ifaddress.ErrFixedBySystem, "es", "establece una dirección estática en esta interfaz"},
		{ifaddress.ErrNoDHCP, "en", "neither DHCP nor a static address"},
		{ifaddress.ErrTrialRunning, "en", "A change is already on trial"},
		{fmt.Errorf("%w: %w", ipconfig.ErrPutBack, ifaddress.ErrNoAddress), "en", "no address"},
		{ipconfig.ErrAddressInUse, "en", `already in use on the network."`},
		{
			fmt.Errorf("%w: %w", ipconfig.ErrPutBack, ipconfig.ErrAddressInUse), "es",
			"ya está en uso en la red. Se ha restaurado la configuración anterior.",
		},
		{ipconfig.ErrNotPutBack, "en", "may now have other settings than before"},
		{ipconfig.ErrNotPutBack, "es", "una configuración distinta de la anterior"},
	} {
		for _, cause := range []error{errors.New("netsh set address: exit status 1"), os.ErrPermission} {
			for _, mode := range []string{ipconfig.ModeDHCP, ipconfig.ModeStatic} {
				s := &Server{
					netMgr: netif.NewMockManager(netif.DefaultMockConfig()),
					networkIP: ipconfig.NewService(
						&failingHardware{err: fmt.Errorf("%w: %w", tc.outcome, cause)}),
				}
				ApproveInterfacesForTest(t, s, "eth0")
				r := httptest.NewRequest(
					http.MethodPut,
					"/",
					strings.NewReader(`{"interface":"eth0","mode":"`+mode+`"}`),
				)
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

// The form shows what the interface is set to, and before a click why it cannot
// be set otherwise.
func TestTheAddressFormShowsTheInterfaceItself(t *testing.T) {
	hardware := &setHardware{now: ipconfig.Settings{
		Mode: ipconfig.ModeStatic, StaticIP: ipconfig.StaticIP{Address: "192.0.2.10", Netmask: "255.255.255.0"},
		NoStatic: fmt.Errorf("%w: networkd", ifaddress.ErrFixedBySystem),
	}}
	s := &Server{
		netMgr:    netif.NewMockManager(netif.DefaultMockConfig()),
		networkIP: ipconfig.NewService(hardware),
	}
	get := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		i18n.Middleware()(http.HandlerFunc(s.handleIPSettings)).ServeHTTP(w, r)
		return w
	}
	var got IPSettingsResponse
	if err := json.Unmarshal(get().Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Interface != "eth0" || got.Mode != "static" || got.Address != "192.0.2.10" || got.NoDHCP != nil {
		t.Errorf("%+v", got)
	}
	if got.NoStatic == nil || !strings.Contains(got.NoStatic.Message, "sets a static address on this interface") ||
		got.NoStatic.Hint == "" {
		t.Errorf("no reason against a static address: %+v", got.NoStatic)
	}

	hardware.err = errors.New("device busy")
	if w := get(); w.Code < http.StatusBadRequest || !strings.Contains(w.Body.String(), "device busy") {
		t.Errorf("settings that cannot be read: %d %s", w.Code, w.Body)
	}
}

// A trial is kept only as the operator saw it, and both ways out of it name the
// interface.
func TestKeepingAndGoingBack(t *testing.T) {
	trial := &ifaddress.State{
		OnTrial: true, Address: netip.MustParsePrefix("192.0.2.10/24"), SecondsLeft: 240, CanKeep: true,
	}
	hardware := &setHardware{now: ipconfig.Settings{Mode: ipconfig.ModeStatic, Seeds: trial}}
	s := &Server{
		netMgr:    netif.NewMockManager(netif.DefaultMockConfig()),
		networkIP: ipconfig.NewService(hardware),
	}
	settings, err := s.ipSettings(httptest.NewRequest(http.MethodGet, "/", http.NoBody), "eth0")
	want := IPSettingsSeeds{OnTrial: true, Address: "192.0.2.10/24", SecondsLeft: 240, CanKeep: true}
	if err != nil || settings.Seeds == nil || *settings.Seeds != want {
		t.Errorf("%+v, %v; want %+v", settings.Seeds, err, want)
	}
	post := func(handler http.HandlerFunc, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		i18n.Middleware()(handler).ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
		return w
	}
	for _, handler := range []http.HandlerFunc{
		s.handleIPSettingsKeep, s.handleIPSettingsEndTrial, s.handleIPSettingsReset,
	} {
		if w := post(handler, `{"interface":"eth0"}`); w.Code < http.StatusBadRequest || len(hardware.writes) > 0 {
			t.Errorf("not approved: %d, %q", w.Code, hardware.writes)
		}
	}
	ApproveInterfacesForTest(t, s, "eth0")
	if w := post(
		s.handleIPSettingsKeep,
		`{"interface":"eth0","address":"192.0.2.10"}`,
	); w.Code < http.StatusBadRequest {
		t.Errorf("an address without its prefix: %d", w.Code)
	}
	if w := post(s.handleIPSettingsKeep, `{"interface":"eth0","address":"192.0.2.10/24"}`); w.Code != http.StatusOK {
		t.Errorf("keep: %d %s", w.Code, w.Body)
	}
	if w := post(s.handleIPSettingsKeep, `{"interface":"eth0","address":""}`); w.Code != http.StatusOK {
		t.Errorf("keep DHCP: %d %s", w.Code, w.Body)
	}
	if w := post(s.handleIPSettingsEndTrial, `{"interface":"eth0"}`); w.Code != http.StatusOK {
		t.Errorf("end the trial: %d %s", w.Code, w.Body)
	}
	if w := post(s.handleIPSettingsReset, `{"interface":"eth0"}`); w.Code != http.StatusOK {
		t.Errorf("reset: %d %s", w.Code, w.Body)
	}
	if want := []string{"192.0.2.10/24", "DHCP", "end", "back"}; !slices.Equal(hardware.writes, want) {
		t.Errorf("the helper was asked for %q, want %q", hardware.writes, want)
	}
	for refusal, text := range map[error]string{
		ifaddress.ErrNoAddress:  "the interface has no address",
		ifaddress.ErrNoTrial:    "no longer on trial",
		ifaddress.ErrNoHardware: "can be tried but not kept",
	} {
		hardware.refusal = refusal
		for _, handler := range []http.HandlerFunc{
			s.handleIPSettingsKeep, s.handleIPSettingsEndTrial, s.handleIPSettingsReset,
		} {
			w := post(handler, `{"interface":"eth0"}`)
			if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), text) {
				t.Errorf("%v: %d %s", refusal, w.Code, w.Body)
			}
		}
	}
}

type setHardware struct {
	recordingHardware

	now     ipconfig.Settings
	err     error
	refusal error
}

func (h *setHardware) Keep(_ string, address netip.Prefix) error {
	if h.refusal == nil && address.IsValid() {
		h.writes = append(h.writes, address.String())
	} else if h.refusal == nil {
		h.writes = append(h.writes, "DHCP")
	}
	return h.refusal
}

func (h *setHardware) EndTrial(string) error {
	h.writes = append(h.writes, "end")
	return h.refusal
}

func (h *setHardware) Reset(string) error {
	h.writes = append(h.writes, "back")
	return h.refusal
}

func (h *setHardware) Settings(string) (ipconfig.Settings, error) { return h.now, h.err }

type recordingHardware struct{ writes []string }

func (*recordingHardware) Settings(string) (ipconfig.Settings, error) {
	return ipconfig.Settings{}, nil
}

func (h *recordingHardware) ConfigureStaticIP(iface string, _ ipconfig.StaticIP) error {
	h.writes = append(h.writes, iface)
	return nil
}

func (h *recordingHardware) Keep(iface string, _ netip.Prefix) error {
	h.writes = append(h.writes, iface)
	return nil
}

func (h *recordingHardware) EndTrial(iface string) error {
	h.writes = append(h.writes, iface)
	return nil
}

func (h *recordingHardware) Reset(iface string) error {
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
func (*recordingHardware) RefreshInterfaces() error { return nil }

// changingRadio records the interfaces it is told to connect and disconnect.
type changingRadio struct {
	scanRadio

	hardware *recordingHardware
}

func (r changingRadio) Connect(iface, _, _ string) (*wifi.ConnectionResult, error) {
	r.hardware.writes = append(r.hardware.writes, iface)
	return &wifi.ConnectionResult{Success: true}, nil
}

func (r changingRadio) Disconnect(iface string) (*wifi.ConnectionResult, error) {
	r.hardware.writes = append(r.hardware.writes, iface)
	return &wifi.ConnectionResult{Success: true}, nil
}

// changeServer records in hardware every change to an interface, with selected
// as the interface selected for the network and for Wi-Fi.
func changeServer(hardware *recordingHardware, selected string) *Server {
	interfaces := netif.DefaultMockConfig()
	interfaces.CurrentInterface = selected
	record := func(iface string, _ int) error { return hardware.SetMTU(iface, 0) }
	return &Server{
		netMgr:    netif.NewMockManager(interfaces),
		networkIP: ipconfig.NewService(hardware),
		vlanSeam:  vlanSeam{func() bool { return true }, record, record},
		wifiManagement: troubleshooting.NewManagement(
			changingRadio{hardware: hardware}, wirelessNames{}, fixedWiFiInterface(selected)),
	}
}

// requireChange checks that eth0 was changed, or that nothing was and the answer
// is refusal.
func requireChange(t *testing.T, w *httptest.ResponseRecorder, writes []string, refusal apierr.Code) {
	t.Helper()
	if refusal == "" {
		if w.Code != http.StatusOK || !slices.Equal(writes, []string{"eth0"}) {
			t.Errorf("%d, changed %q, want 200 and eth0: %s", w.Code, writes, w.Body)
		}
		return
	}
	if got := decodeErr(t, w); got.Code != string(refusal) || got.Field != "interface" {
		t.Errorf("refused with %+v, want %s on interface", got, refusal)
	}
	if len(writes) != 0 {
		t.Errorf("changed %q", writes)
	}
}

// A change goes to the interface the request names, and only when it is
// approved and still the selected one.
func TestAChangeGoesOnlyToTheNamedApprovedInterface(t *testing.T) {
	host := loopbackName(t)
	changes := []struct {
		name, method, rest string
		handler            func(*Server) http.HandlerFunc
	}{
		{"DHCP", http.MethodPut, `"mode":"dhcp"`, func(s *Server) http.HandlerFunc { return s.handleIPSettings }},
		{
			"address", http.MethodPut, `"mode":"static","address":"192.0.2.10","netmask":"255.255.255.0"`,
			func(s *Server) http.HandlerFunc { return s.handleIPSettings },
		},
		{"MTU", http.MethodPost, `"mtu":1400`, func(s *Server) http.HandlerFunc { return s.handleSetMTU }},
		{"new VLAN", http.MethodPost, `"vlanId":10`, func(s *Server) http.HandlerFunc { return s.handleVLANInterface }},
		{
			"removed VLAN", http.MethodDelete, `"vlanId":10`,
			func(s *Server) http.HandlerFunc { return s.handleVLANInterface },
		},
		{
			"join Wi-Fi",
			http.MethodPost,
			`"ssid":"lab"`,
			func(s *Server) http.HandlerFunc { return s.handleWiFiConnect },
		},
		{"leave Wi-Fi", http.MethodPost, "", func(s *Server) http.HandlerFunc { return s.handleWiFiDisconnect }},
	}
	requests := []struct {
		name, iface, selected string
		approved              []string
		want                  apierr.Code
	}{
		{"none named", "", "eth0", []string{"eth0"}, apierr.InvalidInput},
		{"not a name", `not a\"name`, "eth0", []string{"eth0"}, apierr.InvalidInput},
		{"not on this computer", "seed-nosuch0", "eth0", []string{"eth0"}, apierr.InterfaceNotFound},
		{"not approved", host, host, []string{"eth0"}, apierr.InterfaceNotApproved},
		{"approved, no longer selected", "eth0", host, []string{"eth0"}, apierr.Precondition},
		{"approved and selected", "eth0", "eth0", []string{"eth0"}, ""},
	}
	for _, change := range changes {
		for _, request := range requests {
			t.Run(change.name+"/"+request.name, func(t *testing.T) {
				hardware := &recordingHardware{}
				s := changeServer(hardware, request.selected)
				ApproveInterfacesForTest(t, s, request.approved...)
				body := strings.TrimSuffix(`{"interface":"`+request.iface+`",`+change.rest, ",") + "}"
				w := httptest.NewRecorder()
				change.handler(s)(w, httptest.NewRequest(change.method, "/", strings.NewReader(body)))
				requireChange(t, w, hardware.writes, request.want)
			})
		}
	}
}
