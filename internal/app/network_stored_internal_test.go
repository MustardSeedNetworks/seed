// SPDX-License-Identifier: BUSL-1.1

package app

import (
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/netif"
	"github.com/MustardSeedNetworks/seed/internal/network/ipconfig"
)

// Seed validates its configuration when it starts, so whatever a change of the
// address stores has to pass.
func TestAStoredAddressPassesTheCheckAtStart(t *testing.T) {
	for _, gateway := range []string{"192.0.2.1", ""} {
		cfg := config.DefaultConfig()
		cfg.Auth.DefaultPasswordHash = "hash"
		path := filepath.Join(t.TempDir(), "config.json")
		manager := netif.NewMockManager(netif.DefaultMockConfig())
		network := NewNetworkIP(func() *netif.Manager { return manager }, cfg, path)

		err := network.Apply("eth0", ipconfig.ModeStatic, ipconfig.StaticIP{
			Address: "192.0.2.10", Netmask: "255.255.255.0", Gateway: gateway,
		})
		if err != nil {
			t.Fatalf("gateway %q: %v", gateway, err)
		}
		stored, err := config.Load(path)
		if err != nil {
			t.Fatalf("gateway %q: %v", gateway, err)
		}
		if err = stored.Validate(); err != nil {
			t.Errorf("gateway %q: Seed would not start: %v", gateway, err)
		}
	}
}
