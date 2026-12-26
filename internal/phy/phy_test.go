package phy_test

import (
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/phy"
)

// Nothing is reported for an interface this computer does not have, on every
// system and whatever tools it has installed.
func TestAMissingInterfaceHasNoPowerAndNoModule(t *testing.T) {
	t.Parallel()
	d := phy.NewDetector("seed-nosuch0")
	if got := d.GetPoEStatus(); got == nil || *got != (phy.PoEStatus{}) {
		t.Errorf("GetPoEStatus = %+v, want nothing detected", got)
	}
	if got := d.GetSFPInfo(); got == nil || *got != (phy.SFPInfo{}) {
		t.Errorf("GetSFPInfo = %+v, want no module", got)
	}
}
