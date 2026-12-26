package api

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/netif"
)

func TestCollectLinkData_SaysWhenTheInterfaceIsGone(t *testing.T) {
	cfg := netif.DefaultMockConfig()
	s := &Server{netMgr: netif.NewMockManager(cfg)}
	require.NotContains(t, s.collectLinkData(), "missing")

	delete(cfg.Interfaces, cfg.CurrentInterface)
	s.netMgr = netif.NewMockManager(cfg)
	require.Equal(t, map[string]any{
		"interface": cfg.CurrentInterface,
		"linkUp":    false,
		"carrier":   false,
		"hasIP":     false,
		"missing":   true,
	}, s.collectLinkData())

	cfg.CurrentInterface = ""
	s.netMgr = netif.NewMockManager(cfg)
	require.Nil(t, s.collectLinkData())
}
