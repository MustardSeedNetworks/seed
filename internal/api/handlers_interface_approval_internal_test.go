package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/ifpolicy"

	"github.com/MustardSeedNetworks/seed/internal/dhcp"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/qos"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
	"github.com/MustardSeedNetworks/seed/internal/netif"
	"github.com/MustardSeedNetworks/seed/internal/testutil"
	wificapture "github.com/MustardSeedNetworks/seed/internal/wifi/capture"
)

const approvalsPath = APIVersionPrefix + "/interfaces/approvals"

// approvalServer is a routed server whose approvals file is the test's own,
// approving nothing yet.
func approvalServer(t *testing.T) *Server {
	t.Helper()
	s := ssoGateServer(t)
	ApproveInterfacesForTest(t, s)
	return s
}

func approve(t *testing.T, s *Server, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	return w
}

// The approval route takes an administrator who re-entered the password;
// the approval then applies with no restart, and a second one is "present".
func TestInterfaceApprovalRoute(t *testing.T) {
	s := approvalServer(t)
	iface := loopbackName(t)
	body := `{"name":"` + iface + `"}`

	tests := []struct {
		name     string
		req      func() *http.Request
		want     int
		wantCode string
		wantBody InterfaceApprovalResponse
	}{
		{
			name:     "viewer",
			req:      func() *http.Request { return authedRequest(t, s, http.MethodPost, approvalsPath, "viewer", body) },
			want:     http.StatusForbidden,
			wantCode: string(apierr.PermissionDenied),
		},
		{
			name:     "admin without the password step-up",
			req:      func() *http.Request { return authedRequest(t, s, http.MethodPost, approvalsPath, "admin", body) },
			want:     http.StatusForbidden,
			wantCode: string(apierr.PermissionDenied),
		},
		{
			name: "admin approves a host interface",
			req: func() *http.Request {
				return withStepUp(t, s, authedRequest(t, s, http.MethodPost, approvalsPath, "admin", body))
			},
			want:     http.StatusOK,
			wantBody: InterfaceApprovalResponse{Name: iface, Outcome: string(ifpolicy.Added)},
		},
		{
			name: "approving it again",
			req: func() *http.Request {
				return withStepUp(t, s, authedRequest(t, s, http.MethodPost, approvalsPath, "admin", body))
			},
			want:     http.StatusOK,
			wantBody: InterfaceApprovalResponse{Name: iface, Outcome: string(ifpolicy.Present)},
		},
		{
			name: "an interface this host does not have",
			req: func() *http.Request {
				return withStepUp(t, s, authedRequest(t, s, http.MethodPost, approvalsPath, "admin",
					`{"name":"seed-nosuch0"}`))
			},
			want:     http.StatusNotFound,
			wantCode: string(apierr.InterfaceNotFound),
		},
	}
	for _, tt := range tests {
		w := approve(t, s, tt.req())
		require.Equal(t, tt.want, w.Code, "%s: %s", tt.name, w.Body.String())
		if tt.wantCode != "" {
			var got apierr.Error
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
			require.Equal(t, tt.wantCode, string(got.Code), tt.name)
			continue
		}
		var got InterfaceApprovalResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
		require.Equal(t, tt.wantBody, got, tt.name)
	}

	ok, err := s.interfaces.IsApproved(iface)
	require.NoError(t, err)
	require.True(t, ok, "the approval did not reach the file")
}

// Every operation that sends or captures on a host interface refuses one no
// administrator approved, naming the action and the command, and runs once
// it is approved.
func TestGatedOperationsRefuseAnUnapprovedInterface(t *testing.T) {
	names, err := hostInterfaceNames()
	if err != nil || len(names) == 0 {
		t.Skip("no interfaces available on this host")
	}
	iface := names[0]
	var renewed string
	tests := []struct {
		name    string
		handler func(*Server) http.HandlerFunc
		method  string
		body    string
		action  string
	}{
		{
			name: "DHCP renew",
			handler: func(s *Server) http.HandlerFunc {
				s.renewSupportedFn = func() bool { return true }
				s.renewLeaseFn = func(_ context.Context, name string) error { renewed = name; return nil }
				return s.handleRenewDHCPLease
			},
			method: http.MethodPost,
			body:   `{"interface":"` + iface + `"}`,
			action: "renew the DHCP lease",
		},
		{
			name: "DHCP lease test",
			handler: func(s *Server) http.HandlerFunc {
				return s.handleDHCPLease
			},
			method: http.MethodPost,
			body:   `{"interface":"` + iface + `"}`,
			action: "run the DHCP test",
		},
		{
			name: "VLAN sub-interface",
			handler: func(s *Server) http.HandlerFunc {
				stub := serverWithStubbedVLAN(true, nil, nil)
				s.vlanSeam, s.netMgr = stub.vlanSeam, stub.netMgr
				return s.handleVLANInterface
			},
			method: http.MethodPost,
			body:   `{"interface":"` + iface + `","vlanId":100}`,
			action: "change VLAN sub-interfaces",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &Server{}
			ApproveInterfacesForTest(t, s)
			h := tt.handler(s)
			w := httptest.NewRecorder()
			h(w, httptest.NewRequest(tt.method, "/", strings.NewReader(tt.body)))

			require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
			var got apierr.Error
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
			require.Equal(t, apierr.InterfaceNotApproved, got.Code)
			require.Equal(t, "interface", got.Field)
			require.Contains(t, got.Message, tt.action)
			require.Contains(t, got.Hint, ifapproval.Command("approve", iface))
		})
	}
	require.Empty(t, renewed, "a renewal ran on an unapproved interface")
}

// POST /jobs refuses a job that would send or capture on an unapproved
// interface before creating it, so the client gets the 403 rather than a job
// that fails.
func TestJobsRefuseAnUnapprovedInterface(t *testing.T) {
	s := approvalServer(t)
	iface := loopbackName(t)
	tests := []struct {
		kind, params, action string
	}{
		{packetCaptureJobKind, `{"interface":"` + iface + `"}`, "capture packets"},
		{multicastObserveJobKind, `{"interface":"` + iface + `"}`, "listen for multicast traffic"},
		{
			multicastListenJobKind, `{"group":"239.1.1.1","port":5004,"interface":"` + iface + `"}`,
			"listen for multicast traffic",
		},
		{
			qosSingleHostJobKind, `{"sendInterface":"` + iface + `","captureInterface":"seed-nosuch0"}`,
			"run the DSCP check",
		},
	}
	for _, tt := range tests {
		body := `{"kind":"` + tt.kind + `","params":` + tt.params + `}`
		w := approve(t, s, authedRequest(t, s, http.MethodPost, jobsPath, "admin", body))
		require.Equal(t, http.StatusForbidden, w.Code, "%s: %s", tt.kind, w.Body.String())
		var got apierr.Error
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
		require.Equal(t, apierr.InterfaceNotApproved, got.Code, tt.kind)
		require.Contains(t, got.Message, tt.action, tt.kind)
	}
}

// Browsing mDNS sends queries out of the interface, so it needs approval.
func TestBonjourBrowseRefusesAnUnapprovedInterface(t *testing.T) {
	s := approvalServer(t)
	path := APIVersionPrefix + "/discovery/bonjour?window=1&interface=" + loopbackName(t)

	w := approve(t, s, authedRequest(t, s, http.MethodGet, path, "admin", ""))
	require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
	var got apierr.Error
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	require.Equal(t, apierr.InterfaceNotApproved, got.Code)
	require.Contains(t, got.Message, "browse mDNS services")
}

// A single-host DSCP check needs both of its interfaces approved; a request
// missing one or naming one twice is left to the check's own error.
func TestQoSRefusalNeedsBothInterfaces(t *testing.T) {
	s := &Server{}
	// Approved names no host has, so host[0] is unapproved on every runner.
	ApproveInterfacesForTest(t, s, "seedtest0", "seedtest1")
	loc := i18n.NewLocalizer(i18n.DefaultLanguage)
	host, err := hostInterfaceNames()
	require.NoError(t, err)
	require.NotEmpty(t, host)

	tests := []struct {
		name string
		req  qos.SingleHostRequest
		want bool
	}{
		{"both approved", qos.SingleHostRequest{SendInterface: "seedtest1", CaptureInterface: "seedtest0"}, false},
		{"capture unapproved", qos.SingleHostRequest{SendInterface: "seedtest1", CaptureInterface: host[0]}, true},
		{"send unapproved", qos.SingleHostRequest{SendInterface: host[0], CaptureInterface: "seedtest0"}, true},
		{"one missing", qos.SingleHostRequest{SendInterface: host[0]}, false},
		{"one named twice", qos.SingleHostRequest{SendInterface: host[0], CaptureInterface: host[0]}, false},
	}
	for _, tt := range tests {
		require.Equal(t, tt.want, s.qosRefusal(loc, tt.req) != nil, tt.name)
	}
}

// A failed approval names the next step: the command, the helper, or the
// file's own fault.
func TestApprovalFailureNamesTheNextStep(t *testing.T) {
	s := &Server{interfaces: ifapproval.Own(filepath.Join(t.TempDir(), ifapproval.FileName))}
	loc := i18n.NewLocalizer(i18n.DefaultLanguage)
	tests := []struct {
		name     string
		err      error
		wantCode apierr.Code
		wantHint string
	}{
		{"no helper", ifpolicy.ErrNeedsOperator, apierr.PermissionDenied, ifapproval.Command("approve", "eth1")},
		{
			"helper: no such interface",
			&ifpolicy.RefusedError{Reply: ifpolicy.Reply{Verdict: ifpolicy.VerdictNotFound}},
			apierr.InterfaceNotFound, "",
		},
		{
			"helper: untrusted file",
			&ifpolicy.RefusedError{Reply: ifpolicy.Reply{Verdict: ifpolicy.VerdictUntrusted}},
			apierr.ConfigInvalid, "sudo chown root",
		},
		{
			"helper: other refusal",
			&ifpolicy.RefusedError{Reply: ifpolicy.Reply{Verdict: ifpolicy.VerdictFailed, Message: "disk full"}},
			apierr.Internal, "journalctl",
		},
		{"malformed file", ifpolicy.ErrMalformed, apierr.ConfigInvalid, "one interface per line"},
		{"another writer", ifpolicy.ErrBusy, apierr.Unavailable, "Wait"},
		{"two of the name", ifapproval.ErrSameName, apierr.Precondition, "Rename one"},
		{"no identity", ifapproval.ErrNoGUID, apierr.Precondition, "another adapter"},
		{"no such adapter", ifapproval.ErrNoAdapter, apierr.InterfaceNotFound, ""},
		{"adapters unreadable", ifapproval.ErrAdaptersUnreadable, apierr.Internal, ""},
		{"anything else", errors.New("boom"), apierr.Internal, ""},
	}
	for _, tt := range tests {
		got := s.approvalFailure(loc, "eth1", tt.err)
		require.Equal(t, tt.wantCode, got.Code, tt.name)
		require.Contains(t, got.Hint, tt.wantHint, tt.name)
	}
}

// A name that has no command gets a hint without one, in both languages.
func TestApprovalFailureForANameWithoutCommand(t *testing.T) {
	s := &Server{interfaces: ifapproval.Own(filepath.Join(t.TempDir(), ifapproval.FileName))}
	for _, lang := range []string{"en", "es"} {
		loc := i18n.NewLocalizer(lang)
		for _, err := range []error{
			ifpolicy.ErrNeedsOperator,
			&ifpolicy.RefusedError{Reply: ifpolicy.Reply{Verdict: ifpolicy.VerdictFailed, Message: "disk full"}},
		} {
			hint := s.approvalFailure(loc, "LAN & more", err).Hint
			require.NotEmpty(t, hint)
			require.NotContains(t, hint, "errors.")
			require.NotContains(t, hint, "LAN & more")
			require.NotContains(t, hint, "``")
		}
	}
}

// The interface list marks each interface with whether it is approved.
func TestInterfaceListMarksApprovals(t *testing.T) {
	s := interfaceTestServer("eth0", nil)
	ApproveInterfacesForTest(t, s, "eth0")
	w := serve(t, s.handleInterfaces, "/api/v1/interfaces")

	var resp CategorizedInterfacesResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	approved := map[string]bool{}
	for _, iface := range append(resp.Ethernet, resp.WiFi...) {
		approved[iface.Name] = iface.Approved
	}
	require.Equal(t, map[string]bool{"eth0": true, "wlan0": false}, approved)
}

// Only a name in the approvals file passes the gate: a pseudo-device or a
// name this host lacks is refused, never waved through to the action.
func TestInterfaceRefusalFailsClosed(t *testing.T) {
	s := &Server{}
	ApproveInterfacesForTest(t, s, "eth9")
	loc := i18n.NewLocalizer(i18n.DefaultLanguage)
	host, err := hostInterfaceNames()
	require.NoError(t, err)
	require.NotEmpty(t, host)

	tests := []struct {
		name string
		want apierr.Code
	}{
		{"eth9", ""},
		{host[0], apierr.InterfaceNotApproved},
		{"any", apierr.InterfaceNotFound},
		{`\Device\NPF_{00000000-0000-0000-0000-000000000000}`, apierr.InterfaceNotFound},
	}
	for _, tt := range tests {
		refusal := s.interfaceRefusal(loc, tt.name, actionCapture)
		if tt.want == "" {
			require.Nil(t, refusal, tt.name)
			continue
		}
		require.NotNil(t, refusal, tt.name)
		require.Equal(t, tt.want, refusal.Code, tt.name)
	}
}

// A background listener on an unapproved interface is skipped, not started.
func TestBackgroundListenerNeedsAnApprovedInterface(t *testing.T) {
	s := &Server{}
	ApproveInterfacesForTest(t, s, "eth9")
	host, err := hostInterfaceNames()
	require.NoError(t, err)
	require.NotEmpty(t, host)

	require.True(t, s.backgroundInterfaceApproved("voip", "eth9", actionCapture))
	require.False(t, s.backgroundInterfaceApproved("voip", host[0], actionCapture))
}

// Starting the rogue DHCP detector captures on its interface, so it needs
// approval, and nothing starts without it.
func TestRogueDHCPStartRefusesAnUnapprovedInterface(t *testing.T) {
	iface := loopbackName(t)
	cfg := testutil.NewConfigBuilder().WithInterface(iface).Build()
	cfg.DHCP.RogueDetection.Enabled = true
	s := NewTestServerWithConfig(cfg)
	s.rogueDet = dhcp.NewRogueDetector(&dhcp.RogueDetectorConfig{Interface: iface})

	w := httptest.NewRecorder()
	s.handleRogueDHCPAction(w, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"action":"start"}`)),
		slog.New(slog.DiscardHandler), i18n.NewLocalizer(i18n.DefaultLanguage))

	require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
	var got apierr.Error
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	require.Equal(t, apierr.InterfaceNotApproved, got.Code)
	require.Contains(t, got.Message, "watch for rogue DHCP servers")
	require.False(t, s.rogueDetector().IsRunning())
}

// Monitor-mode capture on an interface no administrator approved is dropped
// before the background components start; an approved one is kept.
func TestWiFiCaptureNeedsAnApprovedInterface(t *testing.T) {
	host, err := hostInterfaceNames()
	require.NoError(t, err)
	require.NotEmpty(t, host)
	approved := ifapproval.Own(filepath.Join(t.TempDir(), ifapproval.FileName))
	_, err = approved.Approve(t.Context(), host[0])
	require.NoError(t, err)

	for _, tt := range []struct {
		name  string
		store ifapproval.Store
		kept  bool
	}{
		{"unapproved", ifapproval.Own(filepath.Join(t.TempDir(), ifapproval.FileName)), false},
		{"approved", approved, true},
	} {
		dir := t.TempDir()
		bg := &BackgroundComponents{WiFiCapture: wificapture.New(nil, nil, host[0])}
		s := MustNewServer(t, Deps{
			Config:     testutil.NewConfigBuilder().WithPort(8080).Build(),
			ConfigPath: filepath.Join(dir, "seed.json"),
			NetManager: netif.NewMockManager(netif.DefaultMockConfig()),
			Background: bg,
			Interfaces: tt.store,
		})
		t.Cleanup(s.Close)
		require.Equal(t, tt.kept, bg.WiFiCapture != nil, tt.name)
	}
}
