// SPDX-License-Identifier: BUSL-1.1

package app

import (
	"context"
	"fmt"
	"strconv"

	"github.com/MustardSeedNetworks/seed/internal/license"
)

// settingKeyLicenseLastTier holds the edition the last run started on.
const settingKeyLicenseLastTier = "license.last_tier"

// RecordLicenseTier stores the edition this run starts on and returns the one
// the last run started on. A first run has none and returns tier itself.
func RecordLicenseTier(ctx context.Context, p *Persistence, tier license.Tier) (license.Tier, error) {
	settings := p.handle().Settings()
	stored, err := settings.GetValue(ctx, settingKeyLicenseLastTier)
	if err != nil {
		return tier, fmt.Errorf("read the last run's edition: %w", err)
	}
	last := tier
	if stored != "" {
		value, parseErr := strconv.Atoi(stored)
		if parseErr != nil {
			return tier, fmt.Errorf("read the last run's edition: %w", parseErr)
		}
		last = license.Tier(value)
	}
	if setErr := settings.Set(ctx, settingKeyLicenseLastTier, strconv.Itoa(int(tier))); setErr != nil {
		return last, fmt.Errorf("store this run's edition: %w", setErr)
	}
	return last, nil
}
