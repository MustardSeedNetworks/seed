package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/netif"
)

// D-SEED-140: a wired scan on an approved interface that has no link or no
// IPv4 address is refused before it starts, naming the interface and the
// interfaces that would work, instead of failing inside the sweep behind a
// generic error.
func TestRequireScannableInterface(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		mutate     func(map[string]*netif.InterfaceInfo)
		wantOK     bool
		wantStatus int
		wantBody   string
	}{
		{
			name:   "linked with an address",
			wantOK: true,
		},
		{
			name: "up without a link or an address",
			mutate: func(m map[string]*netif.InterfaceInfo) {
				m["eth0"].Running = false
				m["eth0"].Addresses = nil
			},
			wantStatus: http.StatusUnprocessableEntity,
			wantBody: `{"code":"interface_down",` +
				`"message":"The selected interface eth0 has no link: no cable, or not joined to a network.",` +
				`"hint":"Switch to an active interface: wlan0.","field":"interface"}`,
		},
		{
			name: "linked with only an IPv6 address",
			mutate: func(m map[string]*netif.InterfaceInfo) {
				m["eth0"].Addresses = []string{"fe80::1/64"}
			},
			wantStatus: http.StatusUnprocessableEntity,
			wantBody: `{"code":"interface_down",` +
				`"message":"The selected interface eth0 has no IPv4 address.",` +
				`"hint":"Switch to an active interface: wlan0.","field":"interface"}`,
		},
		{
			name: "nothing else is active either",
			mutate: func(m map[string]*netif.InterfaceInfo) {
				m["eth0"].Up = false
				m["wlan0"].Up = false
			},
			wantStatus: http.StatusUnprocessableEntity,
			wantBody: `{"code":"interface_down",` +
				`"message":"The selected interface eth0 is down.",` +
				`"hint":"No interface has an IPv4 address. Connect a cable or join a network, then try again.",` +
				`"field":"interface"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s := interfaceTestServer("eth0", tt.mutate)
			ApproveInterfacesForTest(t, s, "eth0")

			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodPost, "/api/v1/discovery/engine/scan", http.NoBody)
			ok := s.requireScannableInterface(w, r, "eth0", actionDiscovery)

			require.Equal(t, tt.wantOK, ok)
			if tt.wantOK {
				require.Zero(t, w.Body.Len())
				return
			}
			require.Equal(t, tt.wantStatus, w.Code)
			var body map[string]any
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			delete(body, "requestId")
			got, err := json.Marshal(body)
			require.NoError(t, err)
			require.JSONEq(t, tt.wantBody, string(got))
		})
	}
}

// The gate every sweep calls, so a scan started as a job or by the scheduled
// rescan gets the same named refusal, not "no IPv4 address found" from deep
// inside the ARP sweep.
func TestDiscoveryScanGateRefusesAnInterfaceThatCannotScan(t *testing.T) {
	t.Parallel()
	s := interfaceTestServer("eth0", func(m map[string]*netif.InterfaceInfo) {
		m["eth0"].Running = false
		m["eth0"].Addresses = nil
	})
	ApproveInterfacesForTest(t, s, "eth0", "wlan0")
	gate := s.discoveryScanGate()

	err := gate("eth0")
	var refusal *apierr.Error
	require.ErrorAs(t, err, &refusal)
	require.Equal(t, apierr.InterfaceDown, refusal.Code)
	require.Equal(t, "The selected interface eth0 has no link: no cable, or not joined to a network.", refusal.Message)
	require.Equal(t, "Switch to an active interface: wlan0.", refusal.Hint)

	require.NoError(t, gate("wlan0"))
}
