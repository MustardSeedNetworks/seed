package ipconfig_test

import (
	"errors"
	"net/netip"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/network/ipconfig"
)

type fakeHW struct {
	staticErr, dhcpErr, mtuErr, refreshErr error
	staticIface, dhcpIface, mtuIface       string
	mtu                                    int
	refreshed                              int
}

func (*fakeHW) Settings(string) (ipconfig.Settings, error) { return ipconfig.Settings{}, nil }

func (h *fakeHW) ConfigureStaticIP(iface string, _ ipconfig.StaticIP) error {
	h.staticIface = iface
	return h.staticErr
}

func (h *fakeHW) ConfigureDHCP(iface string) error { h.dhcpIface = iface; return h.dhcpErr }

func (*fakeHW) Keep(string, netip.Prefix) error { return nil }
func (h *fakeHW) EndTrial(string) error         { return h.dhcpErr }
func (h *fakeHW) Reset(string) error            { return h.dhcpErr }

func (h *fakeHW) SetMTU(iface string, mtu int) error {
	h.mtuIface, h.mtu = iface, mtu
	return h.mtuErr
}
func (h *fakeHW) RefreshInterfaces() error { h.refreshed++; return h.refreshErr }

func TestApplyStaticHappyPath(t *testing.T) {
	hw := &fakeHW{}
	svc := ipconfig.NewService(hw)

	err := svc.Apply("eth0", ipconfig.ModeStatic, ipconfig.StaticIP{Address: "10.0.0.5"})
	if err != nil {
		t.Fatalf("apply static: %v", err)
	}
	if hw.staticIface != "eth0" || hw.refreshed != 1 {
		t.Fatalf("unexpected sequence: iface=%q refreshed=%d", hw.staticIface, hw.refreshed)
	}
}

func TestApplyDHCPHappyPath(t *testing.T) {
	hw := &fakeHW{}
	if err := ipconfig.NewService(hw).Apply("eth1", ipconfig.ModeDHCP, ipconfig.StaticIP{}); err != nil {
		t.Fatalf("apply dhcp: %v", err)
	}
	if hw.dhcpIface != "eth1" || hw.refreshed != 1 {
		t.Fatalf("unexpected dhcp sequence")
	}
}

func TestApplyErrorMapping(t *testing.T) {
	cases := []struct {
		name string
		hw   *fakeHW
		mode string
		want error
	}{
		{"invalid mode", &fakeHW{}, "bogus", ipconfig.ErrInvalidMode},
		{
			"static hw fails",
			&fakeHW{staticErr: errors.New("x")},
			ipconfig.ModeStatic,
			ipconfig.ErrStaticConfig,
		},
		{
			"dhcp hw fails",
			&fakeHW{dhcpErr: errors.New("x")},
			ipconfig.ModeDHCP,
			ipconfig.ErrDHCPConfig,
		},
		{
			"refresh fails",
			&fakeHW{refreshErr: errors.New("x")},
			ipconfig.ModeStatic,
			ipconfig.ErrRefresh,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ipconfig.NewService(tc.hw).Apply("eth0", tc.mode, ipconfig.StaticIP{})
			if !errors.Is(err, tc.want) {
				t.Fatalf("want %v, got %v", tc.want, err)
			}
		})
	}
}

// The interface list is read again also when going back failed on the way.
func TestResetRefreshesTheInterfaces(t *testing.T) {
	failed := errors.New("failed")
	for _, want := range []error{nil, failed} {
		hw := &fakeHW{dhcpErr: want, refreshErr: errors.New("busy")}
		service := ipconfig.NewService(hw)
		if err := service.Reset("eth0"); !errors.Is(err, want) || hw.refreshed != 1 {
			t.Errorf("reset: %v, refreshed %d times; want %v and once", err, hw.refreshed, want)
		}
		if err := service.EndTrial("eth0"); !errors.Is(err, want) || hw.refreshed != 2 {
			t.Errorf("end: %v, refreshed %d times; want %v and twice", err, hw.refreshed, want)
		}
	}
}

func TestSetMTU(t *testing.T) {
	hw := &fakeHW{}
	if err := ipconfig.NewService(hw).SetMTU("wlan0", 9000); err != nil {
		t.Fatalf("set mtu: %v", err)
	}
	if hw.mtuIface != "wlan0" || hw.mtu != 9000 {
		t.Fatalf("set %d on %q, want 9000 on wlan0", hw.mtu, hw.mtuIface)
	}
}

func TestSetMTUError(t *testing.T) {
	hw := &fakeHW{mtuErr: errors.New("eio")}
	if err := ipconfig.NewService(hw).SetMTU("eth0", 1500); !errors.Is(err, ipconfig.ErrSetMTU) {
		t.Fatalf("want ErrSetMTU, got %v", err)
	}
}
