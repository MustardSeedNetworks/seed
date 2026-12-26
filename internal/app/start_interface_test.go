package app_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/netif"
)

// byGUID are the adapters of a computer that remembers them by GUID, as Windows
// does; empty, names are what stays.
type byGUID map[string]string

func (g byGUID) Identify(name string) (string, error) {
	for guid, n := range g {
		if n == name {
			return guid, nil
		}
	}
	return "", nil
}

func (g byGUID) NameNow(name, guid string) (string, error) {
	if guid == "" {
		return name, nil
	}
	if now, ok := g[guid]; ok {
		return now, nil
	}
	return "", errors.New("no such adapter")
}

func start(t *testing.T, cfg *config.InterfaceConfig, names byGUID, present ...string) string {
	t.Helper()
	interfaces := map[string]*netif.InterfaceInfo{}
	for _, name := range present {
		info := &netif.InterfaceInfo{Name: name, Type: netif.InterfaceTypeEthernet}
		if name != "unplugged" {
			info.Up, info.Addresses = true, []string{"192.0.2.1/24"}
		}
		interfaces[name] = info
	}
	mgr := netif.NewMockManager(netif.MockManagerConfig{CurrentInterface: cfg.Chosen.Name, Interfaces: interfaces})
	before := *cfg
	require.NoError(t, app.StartInterface(mgr, cfg, names))
	require.Equal(t, before, *cfg, "a start changed the settings")
	return mgr.GetCurrentInterface()
}

func TestEveryStartUsesTheChosenInterface(t *testing.T) {
	cfg := &config.InterfaceConfig{Chosen: config.ChosenInterface{Name: "eth1"}}
	require.Equal(t, "eth1", start(t, cfg, nil, "eth0", "eth1"))
	require.Equal(t, "eth0", start(t, cfg, nil, "eth0"), "a stand-in while it is missing")
	require.Equal(t, "eth1", start(t, cfg, nil, "eth0", "eth1"), "and it again after that")
	require.Equal(t, "eth1", start(t, cfg, nil), "nothing else is there")

	cfg.Chosen.Name = "unplugged"
	require.Equal(t, "unplugged", start(t, cfg, nil, "eth0", "unplugged"), "without a link it stays the chosen one")
}

func TestAutomaticPicksAgainAtEachStart(t *testing.T) {
	cfg := &config.InterfaceConfig{}
	require.Equal(t, "eth0", start(t, cfg, nil, "eth0", "eth1"))
	require.Equal(t, "eth1", start(t, cfg, nil, "eth1"))
	require.ErrorIs(
		t,
		app.StartInterface(netif.NewMockManager(netif.MockManagerConfig{}), cfg, nil),
		app.ErrNoInterface,
	)
}

func TestARenamedAdapterStaysTheChosenOne(t *testing.T) {
	cfg := &config.InterfaceConfig{Chosen: config.ChosenInterface{Name: "Ethernet 2", GUID: "{A}"}}
	names := byGUID{"{A}": "Lab", "{B}": "Ethernet 2"}
	require.Equal(t, "Lab", start(t, cfg, names, "Ethernet 2", "Lab"))
	delete(names, "{A}")
	require.Equal(t, "Ethernet 1", start(t, cfg, names, "Ethernet 1", "Ethernet 2"),
		"another adapter with the old name is not the chosen one")
}
