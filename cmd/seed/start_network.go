package main

import (
	"fmt"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/netif"
)

// startNetwork builds the interface manager on the interface this start uses.
func startNetwork(cfg *config.Config, names app.InterfaceNames) (*netif.Manager, error) {
	mgr, err := netif.NewManager(cfg.Interface.Chosen.Name)
	if err != nil {
		return nil, fmt.Errorf("read the network interfaces: %w", err)
	}
	if err = app.StartInterface(mgr, &cfg.Interface, names); err != nil {
		return nil, fmt.Errorf("choose a network interface: %w", err)
	}
	return mgr, nil
}
