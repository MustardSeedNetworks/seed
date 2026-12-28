package api

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
	"github.com/MustardSeedNetworks/seed/internal/netif"
)

// These pin the bodies of /api/v1/interface and /api/v1/interfaces to the
// DTOs the OpenAPI document names for them (S6-4, #196).

func interfaceTestServer(current string, mutate func(map[string]*netif.InterfaceInfo)) *Server {
	cfg := netif.DefaultMockConfig()
	cfg.CurrentInterface = current
	if mutate != nil {
		mutate(cfg.Interfaces)
	}
	s := &Server{
		config: config.DefaultConfig(), netMgr: netif.NewMockManager(cfg), interfaces: noApprovalsForTest(),
	}
	s.choice.names = adapterNames{}
	return s
}

func TestInterfaceSelectionResponseShape(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		current string
		mutate  func(map[string]*netif.InterfaceInfo)
		want    string
	}{
		{
			name:    "selected and up",
			current: "eth0",
			want: `{"interface":"eth0","isWireless":false,"available":true,"automatic":true,"type":"ethernet",` +
				`"up":true,"friendlyName":"Ethernet 0"}`,
		},
		{
			name:    "selected and down",
			current: "eth0",
			mutate:  func(m map[string]*netif.InterfaceInfo) { m["eth0"].Up = false },
			want: `{"interface":"eth0","isWireless":false,"available":false,"automatic":true,"type":"ethernet",` +
				`"up":false,"friendlyName":"Ethernet 0",` +
				`"warning":"The selected interface eth0 is down.",` +
				`"warningHint":"Switch to an active interface: wlan0.","activeInterfaces":["wlan0"]}`,
		},
		{
			name:    "selected interface gone",
			current: "eth9",
			want: `{"interface":"eth9","isWireless":false,"available":false,"automatic":true,"up":false,` +
				`"warning":"The selected interface eth9 no longer exists on this host.",` +
				`"warningHint":"Switch to an active interface: eth0, wlan0.","activeInterfaces":["eth0","wlan0"]}`,
		},
		{
			// D-SEED-140: en1 on the owner's Mac was up, unplugged and addressless.
			name:    "selected, up and without an IPv4 address",
			current: "eth0",
			mutate: func(m map[string]*netif.InterfaceInfo) {
				m["eth0"].Running = false
				m["eth0"].Addresses = nil
			},
			want: `{"interface":"eth0","isWireless":false,"available":false,"automatic":true,"type":"ethernet",` +
				`"up":true,"friendlyName":"Ethernet 0",` +
				`"warning":"The selected interface eth0 has no link: no cable, or not joined to a network.",` +
				`"warningHint":"Switch to an active interface: wlan0.","activeInterfaces":["wlan0"]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := interfaceTestServer(tt.current, tt.mutate)
			ApproveInterfacesForTest(t, s, tt.current)
			w := serve(t, s.handleInterface, "/api/v1/interface")
			require.JSONEq(t, tt.want, w.Body.String())
		})
	}
}

// Without the sentence the page shows an interface that works, and nothing says why Seed
// finds no devices.
func TestTheSelectionSaysThatTheInterfaceIsNotApproved(t *testing.T) {
	t.Parallel()
	name := loopbackName(t) // only an interface of this computer can be approved
	s := interfaceTestServer(name, func(m map[string]*netif.InterfaceInfo) {
		info := *m["eth0"]
		info.Name = name
		m[name] = &info
	})
	resp := s.interfaceSelection(httptest.NewRequest(http.MethodGet, "/api/v1/interface", http.NoBody))
	require.True(t, resp.Available)
	require.Contains(t, resp.NotApproved, "no administrator has approved")
	require.Contains(t, resp.NotApprovedHint, ifapproval.Command("approve", name))

	ApproveInterfacesForTest(t, s, name)
	resp = s.interfaceSelection(httptest.NewRequest(http.MethodGet, "/api/v1/interface", http.NoBody))
	require.Empty(t, resp.NotApproved)
	require.Empty(t, resp.NotApprovedHint)
}

// Automatic on the page picks as a start does.
func TestChoosingAutomaticTakesAnApprovedInterface(t *testing.T) {
	t.Parallel()
	s := interfaceTestServer("eth0", nil)
	s.configPath = filepath.Join(t.TempDir(), "seed.json")
	ApproveInterfacesForTest(t, s, "wlan0")
	s.choice.names = s.interfaces
	w := httptest.NewRecorder()
	s.handleInterface(
		w,
		httptest.NewRequest(http.MethodPut, "/api/v1/interface", strings.NewReader(`{"automatic":true}`)),
	)
	require.Equal(t, http.StatusOK, w.Code, w.Body)
	require.Equal(t, "wlan0", s.currentInterface())
}

func TestSetInterfaceResponseShape(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		mutate func(map[string]*netif.InterfaceInfo)
		want   string
	}{
		{
			name: "up",
			want: `{"status":"ok","interface":"wlan0","isWireless":false,"type":"wifi"}`,
		},
		{
			name:   "down",
			mutate: func(m map[string]*netif.InterfaceInfo) { m["wlan0"].Up = false },
			want: `{"status":"ok","interface":"wlan0","isWireless":false,"type":"wifi",` +
				`"warning":"wlan0 is down, so tests on it will fail until it has a link.",` +
				`"warningHint":"Connect the cable or enable the interface, then refresh the page."}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := interfaceTestServer("eth0", tt.mutate)
			s.configPath = filepath.Join(t.TempDir(), "seed.json")
			w := httptest.NewRecorder()
			s.handleInterface(w, httptest.NewRequest(http.MethodPut, "/api/v1/interface",
				strings.NewReader(`{"interface":"wlan0"}`)))
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			require.JSONEq(t, tt.want, w.Body.String())
		})
	}
}

// TestInterfacesAnswersTheCategorizedListing: the flat array the route served
// without ?categorized=true had no consumer, and two shapes on one route
// cannot be one documented body.
func TestInterfacesAnswersTheCategorizedListing(t *testing.T) {
	t.Parallel()
	w := serve(t, interfaceTestServer("eth0", nil).handleInterfaces, "/api/v1/interfaces")
	require.Equal(t,
		[]string{"currentInterface", "currentType", "ethernet", "recommendedEthernet", "recommendedWifi", "wifi"},
		topLevelKeys(t, w.Body.Bytes()))
}
