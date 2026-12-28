package app_test

import (
	"bytes"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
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

func (byGUID) IsApproved(string) (bool, error) { return false, nil }

func start(t *testing.T, cfg *config.InterfaceConfig, names app.InterfaceNames, present ...string) string {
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
	require.Equal(t, "eth1", start(t, cfg, byGUID{}, "eth0", "eth1"))
	require.Equal(t, "eth0", start(t, cfg, byGUID{}, "eth0"), "a stand-in while it is missing")
	require.Equal(t, "eth1", start(t, cfg, byGUID{}, "eth0", "eth1"), "and it again after that")
	require.Equal(t, "eth1", start(t, cfg, byGUID{}), "nothing else is there")

	cfg.Chosen.Name = "unplugged"
	require.Equal(
		t,
		"unplugged",
		start(t, cfg, byGUID{}, "eth0", "unplugged"),
		"without a link it stays the chosen one",
	)
}

func TestAutomaticPicksAgainAtEachStart(t *testing.T) {
	cfg := &config.InterfaceConfig{}
	require.Equal(t, "eth0", start(t, cfg, byGUID{}, "eth0", "eth1"))
	require.Equal(t, "eth1", start(t, cfg, byGUID{}, "eth1"))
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

// approvals are the names an administrator approved.
type approvals struct {
	byGUID

	names []string
	err   error
}

func (a approvals) IsApproved(name string) (bool, error) {
	return slices.Contains(a.names, name), a.err
}

func TestAStartSaysWhenScanningWaitsForAnApproval(t *testing.T) {
	automatic, eth0 := config.ChosenInterface{}, config.ChosenInterface{Name: "eth0"}
	for name, tt := range map[string]struct {
		chosen    config.ChosenInterface
		approvals approvals
		want      string
		waits     bool
	}{
		"automatic, one is approved":               {automatic, approvals{names: []string{"eth1"}}, "eth1", false},
		"automatic, none is approved":              {automatic, approvals{}, "eth0", true},
		"automatic, the approved one is unplugged": {automatic, approvals{names: []string{"unplugged"}}, "eth0", true},
		"chosen, another one is approved":          {eth0, approvals{names: []string{"eth1"}}, "eth0", true},
		"chosen and approved":                      {eth0, approvals{names: []string{"eth0"}}, "eth0", false},
		"the approvals cannot be read":             {automatic, approvals{names: []string{"eth1"}, err: errors.New("no")}, "eth0", true},
	} {
		t.Run(name, func(t *testing.T) {
			var log bytes.Buffer
			before := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
			t.Cleanup(func() { slog.SetDefault(before) })

			require.Equal(
				t,
				tt.want,
				start(t, &config.InterfaceConfig{Chosen: tt.chosen}, tt.approvals, "eth0", "eth1", "unplugged"),
			)
			require.Equal(t, tt.waits, strings.Contains(log.String(), "interface.start_not_approved"), log.String())
			require.Equal(
				t,
				tt.waits,
				strings.Contains(log.String(), ifapproval.Command("approve", "eth0")),
				log.String(),
			)
		})
	}
}
