package netif_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/netif"
)

func host(infos ...netif.InterfaceInfo) *netif.Manager {
	m := map[string]*netif.InterfaceInfo{}
	for i := range infos {
		m[infos[i].Name] = &infos[i]
	}
	return netif.CreateManagerWithInterfaces(m)
}

func noneApproved(string) bool { return false }

func TestWhichInterfaceSeedPicksItself(t *testing.T) {
	const (
		eth, wifi = netif.InterfaceTypeEthernet, netif.InterfaceTypeWiFi
		other, lo = netif.InterfaceTypeOther, netif.InterfaceTypeLoopback
		virtual   = netif.InterfaceTypeVirtual
		up, down  = true, false
	)
	nic := func(name string, kind netif.InterfaceType, isUp bool, addrs ...string) netif.InterfaceInfo {
		return netif.InterfaceInfo{Name: name, Type: kind, Up: isUp, Addresses: addrs}
	}
	tests := []struct {
		name             string
		host             *netif.Manager
		preferred        []string
		withAddress, any string
	}{
		{
			name: "the first by name of several",
			host: host(
				nic("eth2", eth, up, "10.0.2.1/24"),
				nic("eth1", eth, up, "10.0.1.1/24"),
				nic("eth3", eth, up),
			),
			withAddress: "eth1",
			any:         "eth1",
		},
		{
			name:        "Wi-Fi with an address before a cable without",
			host:        host(nic("eth0", eth, up), nic("wlan0", wifi, up, "10.0.0.2/24")),
			withAddress: "wlan0", any: "wlan0",
		},
		{
			name:        "a tunnel only when nothing else has an address",
			host:        host(nic("utun1", other, up, "10.8.0.2/24"), nic("wlan0", wifi, up, "10.0.0.2/24")),
			withAddress: "wlan0", any: "wlan0",
		},
		{
			name:        "a bond",
			host:        host(nic("bond0", other, up, "10.0.0.2/24"), nic("eth0", eth, up)),
			withAddress: "bond0", any: "bond0",
		},
		{
			name: "only a self-assigned address",
			host: host(nic("eth0", eth, up, "169.254.3.4/16")),
			any:  "eth0",
		},
		{
			name: "all down",
			host: host(nic("wlan0", wifi, down), nic("eth0", eth, down, "10.0.0.2/24")),
			any:  "eth0",
		},
		{
			name: "a preferred one, unless it is down",
			host: host(
				nic("eth0", eth, up, "10.0.0.2/24"),
				nic("eth1", eth, down),
				nic("wlan0", wifi, up, "10.0.0.3/24"),
			),
			preferred:   []string{"eth1", "wlan0"},
			withAddress: "wlan0",
			any:         "wlan0",
		},
		{
			name:        "an address before a preferred one without",
			host:        host(nic("eth0", eth, up, "10.0.0.2/24"), nic("eth1", eth, up)),
			preferred:   []string{"eth1"},
			withAddress: "eth0",
			any:         "eth0",
		},
		{
			name: "never loopback or a virtual one",
			host: host(nic("lo", lo, up, "127.0.0.1/8"), nic("docker0", virtual, up, "172.17.0.1/16")),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.withAddress, tt.host.FindWithAddress(tt.preferred, noneApproved))
			require.Equal(t, tt.any, tt.host.FindFirstAvailable(tt.preferred, noneApproved))
		})
	}
}
