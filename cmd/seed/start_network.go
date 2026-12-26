package main

import (
	"fmt"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/logging"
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

// removeOldSettings takes the settings this version no longer has out of the
// service's settings file. Seed starts all the same when it cannot.
func removeOldSettings(path string, write func(path string, data []byte) error) {
	removed, err := config.RemoveOldSettings(path, write)
	switch {
	case err != nil:
		logging.GetLogger().Warn("Settings this version no longer has stay in the settings file",
			"event", "config.old_settings_kept", "path", path, "error", err)
	case removed:
		logging.GetLogger().Info("Removed the settings this version no longer has from the settings file",
			"event", "config.old_settings_removed", "path", path)
	}
}
