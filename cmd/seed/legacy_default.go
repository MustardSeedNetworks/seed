package main

import (
	"fmt"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/config"
)

// retireLegacyDefault runs once at config load. When the stored admin hash
// still verifies the old default password, it replaces the hash with the
// setup placeholder and persists that with save, so the install is unclaimed
// and the old password is dead even if the daemon never finishes starting.
// It reports whether it retired the hash.
func retireLegacyDefault(cfg *config.Config, save func() error) (bool, error) {
	if auth.IsDefaultPasswordHash(cfg.Auth.DefaultPasswordHash) ||
		!auth.IsLegacyDefaultHash(cfg.Auth.DefaultPasswordHash) {
		return false, nil
	}
	cfg.Auth.DefaultPasswordHash = auth.SetupModePlaceholder
	if err := save(); err != nil {
		return true, fmt.Errorf("persist the retired default password: %w", err)
	}
	return true, nil
}

// legacyDefaultNotice is the one line printed when retireLegacyDefault fired.
const legacyDefaultNotice = "The stored admin password was the old default and has been cleared; setup is required."
