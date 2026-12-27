package troubleshooting_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/wifi"
	"github.com/MustardSeedNetworks/seed/internal/wifi/troubleshooting"
)

// fakeHardware is a configurable troubleshooting.Hardware for the management tests.
type fakeHardware struct {
	connectIface string
	managerAvail bool
	scannerAvail bool
	wireless     bool
	radios       []string
	setIface     string
	scannedIface string
	scanNets     []*wifi.ScannedNetwork
	scanErr      error
	connectRes   *wifi.ConnectionResult
	connectErr   error
	disconnRes   *wifi.ConnectionResult
	disconnErr   error
}

func (f *fakeHardware) ManagerAvailable() bool { return f.managerAvail }
func (f *fakeHardware) ScannerAvailable() bool { return f.scannerAvail }
func (f *fakeHardware) IsWireless() bool       { return f.wireless }
func (f *fakeHardware) IsWirelessInterface(name string) bool {
	return slices.Contains(f.radios, name)
}

func (f *fakeHardware) SetInterface(name string) {
	f.setIface = name
}

func (f *fakeHardware) Scan(iface string) ([]*wifi.ScannedNetwork, error) {
	f.scannedIface = iface
	return f.scanNets, f.scanErr
}

func (f *fakeHardware) Connect(iface, _, _ string) (*wifi.ConnectionResult, error) {
	f.connectIface = iface
	return f.connectRes, f.connectErr
}

func (f *fakeHardware) Disconnect(string) (*wifi.ConnectionResult, error) {
	return f.disconnRes, f.disconnErr
}

type fakeLister struct{ names []string }

func (f fakeLister) WirelessInterfaceNames() []string { return f.names }

type fakeStore struct {
	resolved string
	saved    string
	saveErr  error
	saveCnt  int
}

func (f *fakeStore) ResolvedWiFiInterface() string { return f.resolved }
func (f *fakeStore) SaveWiFiInterface(name string) error {
	f.saved = name
	f.saveCnt++
	return f.saveErr
}

func TestSettings(t *testing.T) {
	m := troubleshooting.NewManagement(
		&fakeHardware{managerAvail: true, wireless: true},
		fakeLister{names: []string{"wlan0", "wlan1"}},
		&fakeStore{resolved: "wlan0"},
	)
	got := m.Settings()
	if got.Interface != "wlan0" {
		t.Errorf("interface = %q, want wlan0", got.Interface)
	}
	if len(got.AvailableWiFi) != 2 {
		t.Errorf("availableWiFi = %v, want 2 entries", got.AvailableWiFi)
	}
	if !got.IsWireless {
		t.Error("isWireless = false, want true")
	}
}

func TestSettingsNoManager(t *testing.T) {
	m := troubleshooting.NewManagement(
		&fakeHardware{managerAvail: false, wireless: true},
		fakeLister{},
		&fakeStore{resolved: "eth0"},
	)
	if m.Settings().IsWireless {
		t.Error("isWireless = true with no manager, want false")
	}
}

func TestUpdateInterfaceSetsRadioAndSaves(t *testing.T) {
	hw := &fakeHardware{managerAvail: true}
	store := &fakeStore{}
	m := troubleshooting.NewManagement(hw, fakeLister{}, store)

	if err := m.UpdateInterface("wlan2"); err != nil {
		t.Fatalf("UpdateInterface: %v", err)
	}
	if hw.setIface != "wlan2" {
		t.Errorf("radio interface = %q, want wlan2", hw.setIface)
	}
	if store.saved != "wlan2" || store.saveCnt != 1 {
		t.Errorf("store saved = %q cnt=%d, want wlan2 cnt=1", store.saved, store.saveCnt)
	}
}

func TestUpdateInterfaceEmptySkipsRadio(t *testing.T) {
	hw := &fakeHardware{managerAvail: true}
	store := &fakeStore{}
	m := troubleshooting.NewManagement(hw, fakeLister{}, store)

	if err := m.UpdateInterface(""); err != nil {
		t.Fatalf("UpdateInterface: %v", err)
	}
	if hw.setIface != "" {
		t.Errorf("radio interface = %q, want unchanged", hw.setIface)
	}
	if store.saved != "" || store.saveCnt != 1 {
		t.Errorf("store should still persist the empty selection once")
	}
}

func TestScanResolvesAndSucceeds(t *testing.T) {
	nets := []*wifi.ScannedNetwork{{SSID: "office"}}
	hw := &fakeHardware{scannerAvail: true, radios: []string{"wlan0"}, scanNets: nets}
	m := troubleshooting.NewManagement(hw, fakeLister{}, &fakeStore{resolved: "wlan0"})
	got := m.Scan("")
	if got.Interface != "wlan0" || hw.scannedIface != "wlan0" {
		t.Errorf("reported %q, scanned %q, want resolved wlan0 for both", got.Interface, hw.scannedIface)
	}
	if !got.Available || got.Error != "" {
		t.Errorf("available=%v error=%q, want available no error", got.Available, got.Error)
	}
	if len(got.Networks) != 1 {
		t.Errorf("networks = %v, want 1", got.Networks)
	}
}

// Without a new scan the earlier results come through, and are named as such.
func TestScanGivesOldResultsAsOld(t *testing.T) {
	hw := &fakeHardware{
		scannerAvail: true, radios: []string{"wlan0"}, scanNets: []*wifi.ScannedNetwork{{SSID: "office"}},
		scanErr: fmt.Errorf("%w on wlan0: not permitted", wifi.ErrNotScanned),
	}
	m := troubleshooting.NewManagement(hw, fakeLister{}, &fakeStore{resolved: "wlan0"})
	if got := m.Scan(""); !got.Old || !got.Available || got.Error != "" || len(got.Networks) != 1 {
		t.Errorf("got %+v, want the one network, marked as old", got)
	}
	hw.scanErr = nil
	if got := m.Scan(""); got.Old {
		t.Error("a new scan is marked as old")
	}
}

// A requested radio is the one scanned and reported, not the configured one,
// and a request naming a wired interface is refused without a scan (#2881).
func TestScanRequestedInterface(t *testing.T) {
	tests := []struct {
		name        string
		requested   string
		wantScanned string
		wantAvail   bool
		wantErr     string
	}{
		{name: "second radio", requested: "wlan1", wantScanned: "wlan1", wantAvail: true},
		{name: "configured radio", requested: "wlan0", wantScanned: "wlan0", wantAvail: true},
		{
			name:      "wired interface",
			requested: "eth0",
			wantErr:   "eth0 is not a Wi-Fi adapter.",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			hw := &fakeHardware{scannerAvail: true, radios: []string{"wlan0", "wlan1"}}
			m := troubleshooting.NewManagement(hw, fakeLister{}, &fakeStore{resolved: "wlan0"})
			got := m.Scan(tc.requested)
			if got.Interface != tc.requested {
				t.Errorf("interface = %q, want requested %q", got.Interface, tc.requested)
			}
			if hw.scannedIface != tc.wantScanned {
				t.Errorf("scanned %q, want %q", hw.scannedIface, tc.wantScanned)
			}
			if got.Available != tc.wantAvail || got.Error != tc.wantErr {
				t.Errorf("available=%v error=%q, want %v %q", got.Available, got.Error, tc.wantAvail, tc.wantErr)
			}
		})
	}
}

func TestScanDegrades(t *testing.T) {
	tests := []struct {
		name      string
		hw        *fakeHardware
		wantAvail bool
		wantErr   string
		wantHint  string
	}{
		{
			name:     "no scanner",
			hw:       &fakeHardware{scannerAvail: false},
			wantErr:  "The Wi-Fi scanner did not start with the service.",
			wantHint: "restart the service",
		},
		{
			name:     "configured interface is not wireless",
			hw:       &fakeHardware{scannerAvail: true},
			wantErr:  "This host has no Wi-Fi adapter to scan with.",
			wantHint: "Connect a Wi-Fi adapter",
		},
		{
			name: "unrecognised scan failure",
			hw: &fakeHardware{
				scannerAvail: true,
				radios:       []string{"wlan0"},
				scanErr:      errors.New("boom"),
			},
			wantAvail: true,
			wantErr:   "The Wi-Fi scan on wlan0 failed.",
			wantHint:  "event=wifi.scan.failed",
		},
		{
			name: "no privilege is classified",
			hw: &fakeHardware{
				scannerAvail: true,
				radios:       []string{"wlan0"},
				scanErr:      errors.New("scan wlan0: operation not permitted"),
			},
			wantAvail: true,
			wantErr:   "The Wi-Fi scan on wlan0 failed: The service does not have the privilege to open the network interface.",
		},
		{
			name: "adapter gone",
			hw: &fakeHardware{
				scannerAvail: true,
				radios:       []string{"wlan0"},
				scanErr:      errors.New("scan wlan0: no such device"),
			},
			wantAvail: true,
			wantErr:   "The Wi-Fi scan on wlan0 failed: The network interface does not exist on this host.",
			wantHint:  "List the interfaces",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := troubleshooting.NewManagement(tc.hw, fakeLister{}, &fakeStore{resolved: "wlan0"})
			got := m.Scan("")
			if got.Interface != "wlan0" {
				t.Errorf("interface = %q, want resolved wlan0", got.Interface)
			}
			if got.Available != tc.wantAvail {
				t.Errorf("available = %v, want %v", got.Available, tc.wantAvail)
			}
			if got.Error != tc.wantErr {
				t.Errorf("error = %q, want %q", got.Error, tc.wantErr)
			}
			if got.Remediation == "" || !strings.Contains(got.Remediation, tc.wantHint) {
				t.Errorf("remediation = %q, want it to contain %q", got.Remediation, tc.wantHint)
			}
			if got.Networks == nil {
				t.Error("networks is nil, want non-nil empty slice")
			}
		})
	}
}

func TestStatus(t *testing.T) {
	tests := []struct {
		name        string
		hw          *fakeHardware
		adapters    []string
		wantStatus  string
		wantCanScan bool
	}{
		{name: "unavailable", hw: &fakeHardware{}, adapters: nil, wantStatus: "unavailable"},
		{
			name:       "available not selected",
			hw:         &fakeHardware{managerAvail: true, wireless: false},
			adapters:   []string{"wlan0"},
			wantStatus: "available",
		},
		{
			name:        "ready",
			hw:          &fakeHardware{managerAvail: true, wireless: true},
			adapters:    []string{"wlan0"},
			wantStatus:  "ready",
			wantCanScan: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := troubleshooting.NewManagement(tc.hw, fakeLister{names: tc.adapters}, &fakeStore{resolved: "wlan0"})
			got := m.Status("")
			if got.Status != tc.wantStatus {
				t.Errorf("status = %q, want %q", got.Status, tc.wantStatus)
			}
			if got.CanScan != tc.wantCanScan {
				t.Errorf("canScan = %v, want %v", got.CanScan, tc.wantCanScan)
			}
			if got.CurrentInterface != "wlan0" {
				t.Errorf("currentInterface = %q, want resolved wlan0", got.CurrentInterface)
			}
		})
	}
}

func TestConnect(t *testing.T) {
	res := &wifi.ConnectionResult{Success: true}
	hw := &fakeHardware{managerAvail: true, connectRes: res}
	m := troubleshooting.NewManagement(hw, fakeLister{}, &fakeStore{resolved: "wlan0"})
	got, err := m.Connect("wlan1", "ssid", "pw")
	if err != nil || got != res || hw.connectIface != "wlan1" {
		t.Fatalf("Connect = %v, %v on %q; want result, nil on wlan1", got, err, hw.connectIface)
	}
}

func TestConnectNoRadio(t *testing.T) {
	m := troubleshooting.NewManagement(&fakeHardware{managerAvail: false}, fakeLister{}, &fakeStore{})
	if _, err := m.Connect("wlan1", "ssid", ""); !errors.Is(err, troubleshooting.ErrRadioUnavailable) {
		t.Fatalf("err = %v, want ErrRadioUnavailable", err)
	}
}

func TestDisconnectNoRadio(t *testing.T) {
	m := troubleshooting.NewManagement(&fakeHardware{managerAvail: false}, fakeLister{}, &fakeStore{})
	if _, err := m.Disconnect("wlan1"); !errors.Is(err, troubleshooting.ErrRadioUnavailable) {
		t.Fatalf("err = %v, want ErrRadioUnavailable", err)
	}
}
