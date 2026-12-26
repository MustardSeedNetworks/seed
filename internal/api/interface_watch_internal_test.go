package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/netif"
)

// watchServer uses eth0, the first of present, on a computer with those interfaces.
// One whose name begins with wlan is for Wi-Fi.
func watchServer(t *testing.T, path string, tier license.Tier, names adapterNames, present ...string) *Server {
	t.Helper()
	s := choiceServer(t, path, names, present...)
	s.netMgr = netif.NewMockManager(netif.MockManagerConfig{
		CurrentInterface: s.currentInterface(), Interfaces: withWiFi(present...),
	})
	s.licenseMgr = licenseManagerAt(t, tier)
	s.reconcileLinkMonitors()
	return s
}

func withWiFi(names ...string) map[string]*netif.InterfaceInfo {
	interfaces := up(names...)
	for name, info := range interfaces {
		if strings.HasPrefix(name, "wlan") {
			info.Type = netif.InterfaceTypeWiFi
		}
		if strings.HasPrefix(name, "br") {
			info.Type = netif.InterfaceTypeVirtual
		}
	}
	return interfaces
}

func putMonitored(t *testing.T, s *Server, body string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	s.handleMonitoredInterfaces(w,
		httptest.NewRequest(http.MethodPut, "/api/v1/interfaces/monitored", strings.NewReader(body)))
	return w
}

func getMonitored(t *testing.T, s *Server) []MonitoredInterface {
	t.Helper()
	w := httptest.NewRecorder()
	s.handleMonitoredInterfaces(w, httptest.NewRequest(http.MethodGet, "/api/v1/interfaces/monitored", http.NoBody))
	require.Equal(t, http.StatusOK, w.Code, w.Body)
	var resp MonitoredInterfacesResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	return resp.Interfaces
}

func TestListedInterfacesAreWatchedAtOnceAndAfterARestart(t *testing.T) {
	path := newSettings(t)
	s := watchServer(t, path, license.TierPro, nil, "eth0", "eth1", "eth2", "wlan0")
	require.Empty(t, s.linkMonPool.Interfaces())

	require.Equal(t, http.StatusOK, putMonitored(t, s, `{"interfaces":["eth2","eth0","eth1","eth2"]}`).Code)
	require.Equal(t, []string{"eth1", "eth2"}, s.linkMonPool.Interfaces(), "eth0 has a monitor of its own")

	s = watchServer(t, path, license.TierPro, nil, "eth0", "eth1", "wlan0")
	require.Equal(t, []string{"eth1", "eth2"}, s.linkMonPool.Interfaces())
	got := getMonitored(t, s)
	require.Len(t, got, 3)
	require.Equal(t, "eth2", got[0].Name)
	require.False(t, got[0].Present)
	require.True(t, got[1].InUse)
	require.True(t, got[2].Present)
	require.False(t, got[2].CountedSince.IsZero())

	require.Equal(t, http.StatusOK, putMonitored(t, s, `{"interfaces":["eth2"]}`).Code, "it is only unplugged")
	require.Equal(t, http.StatusOK, putMonitored(t, s, `{"interfaces":[]}`).Code)
	require.Empty(t, s.linkMonPool.Interfaces())
}

func TestTheLicenseLimitsWhatIsWatched(t *testing.T) {
	path := newSettings(t)
	s := watchServer(t, path, license.TierFree, nil, "eth0", "eth1", "wlan0", "wlan1")
	refused := putMonitored(t, s, `{"interfaces":["eth1"]}`)
	require.Equal(t, http.StatusUnprocessableEntity, refused.Code)
	require.Contains(t, refused.Body.String(), "Without Pro")
	require.Empty(t, getMonitored(t, s))
	require.Equal(t, http.StatusOK, putMonitored(t, s, `{"interfaces":["eth0","wlan1"]}`).Code)
	require.Equal(t, http.StatusUnprocessableEntity, putMonitored(t, s, `{"interfaces":["wlan1","wlan0"]}`).Code)

	s.licenseMgr = licenseManagerAt(t, license.TierPro)
	require.Equal(t, http.StatusOK, putMonitored(t, s, `{"interfaces":["eth1","wlan1","wlan0"]}`).Code)

	// The license ends.
	s.licenseMgr = licenseManagerAt(t, license.TierFree)
	s.reconcileLinkMonitors()
	require.Equal(t, []string{"wlan1"}, s.linkMonPool.Interfaces())
	var stopped []string
	for _, i := range getMonitored(t, s) {
		if i.NeedsLicense {
			require.Empty(t, i.State)
			stopped = append(stopped, i.Name)
		}
	}
	require.Equal(t, []string{"eth1", "wlan0"}, stopped)
	require.Equal(t, http.StatusOK, putMonitored(t, s, `{"interfaces":["wlan0","eth1"]}`).Code, "it may get shorter")
	require.Equal(t, []string{"wlan0"}, s.linkMonPool.Interfaces())
}

func TestSelectingAnInterfaceKeepsTheList(t *testing.T) {
	s := watchServer(t, newSettings(t), license.TierPro, nil, "eth0", "eth1", "eth2")
	require.Equal(t, http.StatusOK, putMonitored(t, s, `{"interfaces":["eth1","eth2"]}`).Code)
	require.Equal(t, http.StatusOK, putInterface(t, s, `{"interface":"eth1"}`).Code)
	require.Equal(t, []string{"eth2"}, s.linkMonPool.Interfaces())
	got := getMonitored(t, s)
	require.Len(t, got, 2)
	require.True(t, got[0].InUse)
}

func TestAListThatCannotBeKeptIsRefused(t *testing.T) {
	same := adapterNames{"{A}": "eth1", "{B}": "eth1"}
	for name, body := range map[string]string{
		"no list":     `{}`,
		"no name":     `{"interfaces":[""]}`,
		"not there":   `{"interfaces":["eth9"]}`,
		"a bridge":    `{"interfaces":["br0"]}`,
		"shared name": `{"interfaces":["eth1"]}`,
	} {
		t.Run(name, func(t *testing.T) {
			s := watchServer(t, newSettings(t), license.TierPro, same, "eth0", "eth1", "br0")
			require.GreaterOrEqual(t, putMonitored(t, s, body).Code, http.StatusBadRequest)
			require.Empty(t, getMonitored(t, s))
		})
	}

	s := watchServer(t, newSettings(t), license.TierPro, nil, "eth0", "eth1")
	s.configPath = t.TempDir() + "/gone/seed.json"
	require.Contains(t, putMonitored(t, s, `{"interfaces":["eth1"]}`).Body.String(), `"os_not_found"`)
	require.Empty(t, getMonitored(t, s))
	require.Empty(t, s.linkMonPool.Interfaces())
}

func TestARenamedAdapterStaysWatched(t *testing.T) {
	names := adapterNames{"{A}": "Ethernet", "{B}": "Ethernet 2"}
	s := watchServer(t, newSettings(t), license.TierPro, names, "Ethernet", "Ethernet 2", "Lab")
	require.Equal(t, http.StatusOK, putMonitored(t, s, `{"interfaces":["Ethernet 2"]}`).Code)
	names["{B}"] = "Lab"
	s.reconcileLinkMonitors()
	require.Equal(t, []string{"Lab"}, s.linkMonPool.Interfaces())
	require.Equal(t, "Lab", getMonitored(t, s)[0].Name)
}

func TestTheInterfaceWatchEndsWithTheServer(t *testing.T) {
	s := watchServer(t, newSettings(t), license.TierPro, nil, "eth0", "eth1")
	s.startInterfaceWatch()
	s.stopInterfaceWatch()
}
