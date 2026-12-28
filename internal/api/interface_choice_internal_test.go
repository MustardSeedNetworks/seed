package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/dhcp"
	"github.com/MustardSeedNetworks/seed/internal/discovery/enumerate"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/netif"
)

// choiceServer is a server at its next start, over the settings file at path, on a
// computer with those interfaces.
func choiceServer(t *testing.T, path string, names adapterNames, present ...string) *Server {
	t.Helper()
	cfg, err := config.Load(path)
	require.NoError(t, err)
	cfg.Server.Port = 0
	cfg.Database.Path = filepath.Join(t.TempDir(), "seed.db")
	cfg.Interface.StartupRetries = 0
	cfg.NetworkDiscovery.Enabled = false
	cfg.DHCP.RogueDetection.Enabled = false
	mgr := netif.NewMockManager(netif.MockManagerConfig{
		CurrentInterface: cfg.Interface.Chosen.Name, Interfaces: up(present...),
	})
	require.NoError(t, app.StartInterface(mgr, &cfg.Interface, names))
	s := MustNewServer(t, Deps{
		Config: cfg, ConfigPath: path, CertDir: t.TempDir(), DataDir: t.TempDir(), NetManager: mgr,
	})
	t.Cleanup(s.Close)
	s.choice.names = names
	s.choice.awaiting.Store(false)
	if chosen := cfg.Interface.Chosen; !chosen.Automatic() {
		name := app.PresentInterface(mgr, chosen, names)
		s.choice.awaiting.Store(name == "" || name != s.currentInterface())
	}
	return s
}

func up(names ...string) map[string]*netif.InterfaceInfo {
	m := map[string]*netif.InterfaceInfo{}
	for _, name := range names {
		m[name] = &netif.InterfaceInfo{
			Name: name, Type: netif.InterfaceTypeEthernet, Up: true, Addresses: []string{"192.0.2.1/24"},
		}
	}
	return m
}

func newSettings(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "seed.json")
	require.NoError(t, config.DefaultConfig().Save(path))
	return path
}

func putInterface(t *testing.T, s *Server, body string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	s.handleInterface(w, httptest.NewRequest(http.MethodPut, "/api/v1/interface", strings.NewReader(body)))
	return w
}

func getSelection(t *testing.T, s *Server) InterfaceSelectionResponse {
	t.Helper()
	w := httptest.NewRecorder()
	s.handleInterface(w, httptest.NewRequest(http.MethodGet, "/api/v1/interface", http.NoBody))
	var resp InterfaceSelectionResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	return resp
}

func TestASelectedInterfaceSurvivesARestart(t *testing.T) {
	path := newSettings(t)
	s := choiceServer(t, path, nil, "eth0", "eth1")
	require.Equal(t, "eth0", s.currentInterface())
	require.True(t, getSelection(t, s).Automatic)

	require.Equal(t, http.StatusOK, putInterface(t, s, `{"interface":"eth1"}`).Code)
	require.Equal(t, "eth1", s.currentInterface())

	s = choiceServer(t, path, nil, "eth0", "eth1")
	got := getSelection(t, s)
	require.Equal(t, "eth1", got.Interface)
	require.False(t, got.Automatic)
	require.Empty(t, got.Awaited)

	missing := choiceServer(t, path, nil, "eth0")
	got = getSelection(t, missing)
	require.Equal(t, "eth0", got.Interface)
	require.Equal(t, "eth1", got.Awaited)
	require.Equal(
		t,
		"eth1, the interface you chose, is not there. Seed uses eth0 until it returns.",
		got.AwaitedMessage,
	)

	require.Equal(t, "eth1", choiceServer(t, path, nil, "eth0", "eth1").currentInterface())

	require.Equal(t, http.StatusOK, putInterface(t, missing, `{"automatic":true}`).Code)
	require.Empty(t, getSelection(t, missing).Awaited)
	require.Equal(t, "eth0", choiceServer(t, path, nil, "eth0", "eth1").currentInterface())
	require.Equal(t, "eth2", choiceServer(t, path, nil, "eth2").currentInterface())
}

func TestASelectedAdapterSurvivesANewName(t *testing.T) {
	path := newSettings(t)
	names := adapterNames{"{A}": "Ethernet 2", "{B}": "Ethernet"}
	s := choiceServer(t, path, names, "Ethernet", "Ethernet 2")
	require.Equal(t, http.StatusOK, putInterface(t, s, `{"interface":"Ethernet 2"}`).Code)

	names["{A}"], names["{B}"] = "Lab", "Ethernet 2"
	require.Equal(t, "Lab", choiceServer(t, path, names, "Ethernet 2", "Lab").currentInterface())
}

func TestASelectionThatCannotBeKeptIsRefused(t *testing.T) {
	path := newSettings(t)
	same := adapterNames{"{A}": "eth1", "{B}": "eth1"}
	for name, body := range map[string]string{
		"neither":     `{}`,
		"both":        `{"interface":"eth1","automatic":true}`,
		"not there":   `{"interface":"eth9"}`,
		"shared name": `{"interface":"eth1"}`,
	} {
		t.Run(name, func(t *testing.T) {
			s := choiceServer(t, path, same, "eth0", "eth1")
			require.GreaterOrEqual(t, putInterface(t, s, body).Code, http.StatusBadRequest)
			require.Equal(t, "eth0", s.currentInterface())
			require.True(t, s.chosenInterface().Automatic())
		})
	}

	s := choiceServer(t, path, nil, "eth0", "eth1")
	s.configPath = filepath.Join(t.TempDir(), "gone", "seed.json")
	w := putInterface(t, s, `{"interface":"eth1"}`)
	require.Contains(t, w.Body.String(), `"os_not_found"`)
	require.Equal(t, "eth0", s.currentInterface())
	require.True(t, s.chosenInterface().Automatic())
}

// waitingServer uses eth0 while it waits for host. That is the loopback, so that
// discovery and the captures find it on this computer.
func waitingServer(t *testing.T) (*Server, string) {
	t.Helper()
	host := loopbackName(t)
	path := newSettings(t)
	cfg, err := config.Load(path)
	require.NoError(t, err)
	cfg.Interface.Chosen.Name = host
	require.NoError(t, cfg.Save(path))
	return choiceServer(t, path, nil, "eth0"), host
}

func TestSeedReturnsToTheChosenInterface(t *testing.T) {
	s, host := waitingServer(t)
	s.takeBetterInterface(context.Background(), time.Now())
	require.Equal(t, "eth0", s.currentInterface(), "it is not there")
	s.netMgr = netif.NewMockManager(netif.MockManagerConfig{CurrentInterface: "eth0", Interfaces: up("eth0", host)})
	now := time.Now()
	look := func(after time.Duration) string {
		s.takeBetterInterface(context.Background(), now.Add(after))
		return s.currentInterface()
	}
	require.Equal(t, "eth0", look(0))
	require.Contains(t, getSelection(t, s).AwaitedMessage, "is back")
	require.Equal(t, "eth0", look(interfaceReturnAfter-time.Second))

	s.choice.index++ // replugged between two looks
	require.Equal(t, "eth0", look(interfaceReturnAfter))

	release, err := s.updates.runs.hold(iperfJobKind)
	require.NoError(t, err)
	require.Equal(t, "eth0", look(3*interfaceReturnAfter), "switched in the middle of a run")
	release()

	require.Equal(t, host, look(3*interfaceReturnAfter))
	require.Empty(t, getSelection(t, s).Awaited)

	data, err := os.ReadFile(filepath.Join(filepath.Dir(s.config.Database.Path), InterfaceInUseFile))
	require.NoError(t, err)
	var noted interfaceInUse
	require.NoError(t, json.Unmarshal(data, &noted))
	require.Equal(t, host, noted.Interface)
	require.Equal(t, host, noted.Chosen)
	require.False(t, noted.Waiting)
	require.False(t, noted.At.IsZero())
}

// After power-on the approved interface can get its address later than another one.
func TestAutomaticChangesToAnApprovedInterfaceThatComesLater(t *testing.T) {
	host := loopbackName(t)
	s := choiceServer(t, newSettings(t), nil, "eth0")
	ApproveInterfacesForTest(t, s, host)
	s.choice.names = s.interfaces
	present := func(names ...string) {
		s.netMgr = netif.NewMockManager(netif.MockManagerConfig{
			CurrentInterface: s.currentInterface(), Interfaces: up(names...),
		})
	}
	now := time.Now()
	look := func(after time.Duration) string {
		s.takeBetterInterface(context.Background(), now.Add(after))
		return s.currentInterface()
	}

	present("eth0", "eth1")
	require.Equal(t, "eth0", look(0))
	require.Equal(t, "eth0", look(time.Hour), "eth1 is not approved either")

	present("eth0", host)
	require.Equal(t, "eth0", look(time.Hour))
	require.Equal(t, "eth0", look(time.Hour+interfaceReturnAfter-time.Second), "it may go away again")
	require.Equal(t, host, look(time.Hour+interfaceReturnAfter))
	require.True(t, s.chosenInterface().Automatic())
}

func TestAutomaticStaysOnAnApprovedInterface(t *testing.T) {
	host := loopbackName(t)
	s := choiceServer(t, newSettings(t), nil, "wan0")
	ApproveInterfacesForTest(t, s, "wan0", host)
	s.choice.names = s.interfaces
	s.netMgr = netif.NewMockManager(netif.MockManagerConfig{CurrentInterface: "wan0", Interfaces: up("wan0", host)})
	require.Equal(t, host, s.netMgr.FindWithAddress(nil, app.Approved(s.choice.names)), "a start would take it")
	now := time.Now()
	s.takeBetterInterface(context.Background(), now)
	s.takeBetterInterface(context.Background(), now.Add(time.Hour))
	require.Equal(t, "wan0", s.currentInterface())
}

func TestAChosenInterfaceStaysWithoutAnApproval(t *testing.T) {
	host := loopbackName(t)
	s := choiceServer(t, newSettings(t), nil, "eth0", host)
	ApproveInterfacesForTest(t, s, host)
	s.choice.names = s.interfaces
	require.Equal(t, http.StatusOK, putInterface(t, s, `{"interface":"eth0"}`).Code)
	now := time.Now()
	s.takeBetterInterface(context.Background(), now)
	s.takeBetterInterface(context.Background(), now.Add(time.Hour))
	require.Equal(t, "eth0", s.currentInterface())
}

// An interface can go away between the look at it and the change to it.
func TestNothingMovesToAnInterfaceThatWentAway(t *testing.T) {
	s, _ := waitingServer(t)
	require.Error(t, s.pointAt("eth9"))
	require.Equal(t, "eth0", s.currentInterface())
	require.NotEqual(t, "eth9", s.gatewayTester().GetInterface())
}

func TestASelectionEndsTheWait(t *testing.T) {
	s, host := waitingServer(t)
	s.netMgr = netif.NewMockManager(netif.MockManagerConfig{CurrentInterface: "eth0", Interfaces: up("eth0", host)})
	require.Equal(t, http.StatusOK, putInterface(t, s, `{"interface":"eth0"}`).Code)
	now := time.Now()
	s.takeBetterInterface(context.Background(), now)
	s.takeBetterInterface(context.Background(), now.Add(time.Hour))
	require.Equal(t, "eth0", s.currentInterface())
}

func TestTheWatchEndsWithTheServer(t *testing.T) {
	s, _ := waitingServer(t)
	s.startInterfaceReturn()
	done := make(chan struct{})
	go func() {
		s.choice.stop()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the watch did not end")
	}
}

// Selecting an interface nobody approved ends discovery and the rogue DHCP
// detector on the one before and starts neither on the new one.
func TestNothingListensAfterSelectingAnUnapprovedInterface(t *testing.T) {
	host := loopbackName(t)
	s := choiceServer(t, newSettings(t), nil, "eth0", host)
	cfg := config.DefaultConfig()
	cfg.NetworkDiscovery = config.NetworkDiscoveryConfig{}
	s.discoverySvc = enumerate.NewService(cfg, enumerate.NewDeviceDiscovery("eth0"), nil)
	s.deviceDisc = s.discoverySvc.DeviceDiscovery()
	require.NoError(t, s.discoverySvc.Start())
	t.Cleanup(s.discoverySvc.Stop)

	ApproveInterfacesForTest(t, s, "eth0")
	s.config.DHCP.RogueDetection.Enabled = true
	opener := &quietOpener{}
	s.rogueDet = dhcp.NewRogueDetector(&dhcp.RogueDetectorConfig{Interface: "eth0"}, dhcp.WithCapture(opener))
	s.syncRogueDetector()
	t.Cleanup(func() { _ = s.rogueDet.Stop() })
	require.True(t, s.rogueDetector().IsRunning())
	times := &quietOpener{}
	s.dhcpMon = dhcp.NewMonitor("eth0", dhcp.WithCapture(times))
	s.startDHCPMonitor()
	t.Cleanup(s.dhcpMon.Stop)
	require.True(t, s.dhcpMon.IsRunning())

	w := putInterface(t, s, `{"interface":"`+host+`"}`)
	require.Equal(t, http.StatusOK, w.Code)
	var resp SetInterfaceResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.NotEmpty(t, resp.Warning)
	require.False(t, s.discoveryService().IsRunning())
	require.Equal(t, host, s.deviceDiscovery().GetInterfaceName())
	require.False(t, s.rogueDetector().IsRunning())
	require.Equal(t, "eth0", opener.iface, "a capture was opened on the unapproved interface")
	require.False(t, s.dhcpMon.IsRunning())
	require.Equal(t, "eth0", times.iface, "a capture was opened on the unapproved interface")

	ApproveInterfacesForTest(t, s, host)
	require.Equal(t, http.StatusOK, putInterface(t, s, `{"interface":"`+host+`"}`).Code)
	require.True(t, s.discoveryService().IsRunning(), "approved, and selected again")
	require.True(t, s.rogueDetector().IsRunning())
	require.Equal(t, host, opener.iface)
	require.True(t, s.dhcpMon.IsRunning())
	require.Equal(t, host, times.iface)
}

func TestAViewerCannotSelectAnInterface(t *testing.T) {
	s, _ := routedServer(t, "viewer1", roles.Viewer)
	before := s.currentInterface()
	req := bearerRequest(http.MethodPut, "/api/v1/interface", s.TestAccessToken(t, "viewer1"))
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	require.Equal(t, http.StatusForbidden, w.Code)
	require.Equal(t, before, s.currentInterface())
}
