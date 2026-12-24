// SPDX-License-Identifier: BUSL-1.1

package license_test

import (
	"slices"
	"testing"
	"time"

	fnd "github.com/MustardSeedNetworks/roots/pkg/license"

	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/license/licensetest"
)

func TestTierString(t *testing.T) {
	t.Parallel()
	cases := []struct {
		tier license.Tier
		want string
	}{
		{license.TierFree, "Free"},
		{license.TierStarter, "Starter"},
		{license.TierPro, "Pro"},
		{license.TierInvalid, "Invalid"},
	}
	for _, c := range cases {
		if got := c.tier.String(); got != c.want {
			t.Errorf("Tier(%d).String() = %q, want %q", c.tier, got, c.want)
		}
	}
}

// TestKeysOfEachTier has a key activate at its tier, through Seed's policy. That the
// key maker's codes and tiers are these is tested where it lives.
func TestKeysOfEachTier(t *testing.T) {
	t.Parallel()
	for _, tier := range []license.Tier{license.TierStarter, license.TierPro} {
		t.Run(tier.String(), func(t *testing.T) {
			t.Parallel()
			issuer := licensetest.NewIssuer(t)
			mgr, err := license.NewManagerWith(issuer.Verifier, t.TempDir())
			if err != nil {
				t.Fatalf("NewManagerWith: %v", err)
			}
			res := mgr.Activate(issuer.Key(t, tier, time.Time{}))
			if !res.Success || res.Tier != int(tier) || license.EffectiveTier(mgr) != tier {
				t.Errorf("Activate = %+v, in force %s", res, license.EffectiveTier(mgr))
			}
		})
	}
}

// TestAKeySignedBySomebodyElse goes to the verifier that Seed ships with.
func TestAKeySignedBySomebodyElse(t *testing.T) {
	t.Parallel()
	info := license.NewVerifier().Validate(licensetest.NewIssuer(t).Key(t, license.TierPro, time.Time{}))
	if info.Valid || info.Reason != fnd.ReasonBadSignature {
		t.Errorf("a key somebody else signed: %q", info.Reason)
	}
}

// TestFeaturesForTier verifies Seed's product policy directly: Starter and Pro
// map to their catalogs and codes (Pro is a superset of Starter); Free and any
// unrecognized tier are rejected so a signed token can't grant more than this
// build knows about.
func TestFeaturesForTier(t *testing.T) {
	t.Parallel()
	p := license.Policy()

	starter, starterCode, ok := p.FeaturesForTier(int(license.TierStarter))
	if !ok {
		t.Fatal("Starter tier not recognized")
	}
	if starterCode != "4001" {
		t.Errorf("Starter code = %q, want 4001", starterCode)
	}

	pro, proCode, ok := p.FeaturesForTier(int(license.TierPro))
	if !ok {
		t.Fatal("Pro tier not recognized")
	}
	if proCode != "4002" {
		t.Errorf("Pro code = %q, want 4002", proCode)
	}
	// Pro is a strict superset of Starter.
	for _, f := range starter {
		if !slices.Contains(pro, f) {
			t.Errorf("Pro missing Starter feature %q", f)
		}
	}
	if len(pro) <= len(starter) {
		t.Errorf("Pro (%d features) should exceed Starter (%d)", len(pro), len(starter))
	}

	for _, tier := range []int{int(license.TierFree), int(license.TierInvalid), 99} {
		if _, _, recognized := p.FeaturesForTier(tier); recognized {
			t.Errorf("tier %d unexpectedly recognized", tier)
		}
	}
}
