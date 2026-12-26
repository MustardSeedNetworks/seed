// SPDX-License-Identifier: BUSL-1.1

package license_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	fnd "github.com/MustardSeedNetworks/roots/pkg/license"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"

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

// TestTheKeysOnSale pins what a key says for each edition: the product, code and
// tier are the values the key maker signs, not Seed's own constants, so a changed
// mapping refuses them here and not a customer's key.
func TestTheKeysOnSale(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		product, code string
		tier          int
		want          license.Tier
		reason        fnd.Reason
	}{
		"Starter":              {"seed", "4001", 1, license.TierStarter, ""},
		"Pro":                  {"seed", "4002", 2, license.TierPro, ""},
		"Pro code, tier 1":     {"seed", "4002", 1, license.TierFree, fnd.ReasonCodeMismatch},
		"Starter code, tier 2": {"seed", "4001", 2, license.TierFree, fnd.ReasonCodeMismatch},
		"no such tier":         {"seed", "4003", 3, license.TierFree, fnd.ReasonUnknownTier},
		"Stem Professional":    {"stem", "2001", 2, license.TierFree, fnd.ReasonWrongProduct},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			issuer := licensetest.NewIssuer(t)
			mgr, err := license.NewManagerWith(issuer.Verifier, t.TempDir())
			if err != nil {
				t.Fatalf("NewManagerWith: %v", err)
			}
			res := mgr.Activate(issuer.Sign(t, fnd.Payload{
				Version: 1, Product: tc.product, Code: tc.code, Serial: "TEST", Tier: tc.tier,
				IssuedAt: time.Now().Unix(),
			}))
			if res.Success != (tc.reason == "") || res.Reason != tc.reason || license.EffectiveTier(mgr) != tc.want {
				t.Errorf("Activate = %+v, in force %s", res, license.EffectiveTier(mgr))
			}
		})
	}
}

func managerOf(t *testing.T, issuer licensetest.Issuer, dir string) *license.Manager {
	t.Helper()
	mgr, err := fnd.NewManagerWithDir(issuer.Verifier, license.Policy(), dir, securedir.Options{})
	if err != nil {
		t.Fatalf("license manager: %v", err)
	}
	return mgr
}

// TestAKeyOfAnEarlierSigningKey: neither entering such a key nor a license file
// that holds one gives anything, and a new key puts it right.
func TestAKeyOfAnEarlierSigningKey(t *testing.T) {
	t.Parallel()
	earlier, current, dir := licensetest.NewIssuer(t), licensetest.NewIssuer(t), t.TempDir()
	old := earlier.Key(t, license.TierPro, time.Time{})
	if res := managerOf(t, earlier, dir).Activate(old); !res.Success {
		t.Fatalf("while it was valid: %+v", res)
	}
	mgr := managerOf(t, current, dir)
	reject, ok := errors.AsType[*fnd.RejectError](mgr.LoadError())
	if mgr.LoadStatus().Usable() || license.EffectiveTier(mgr) != license.TierFree ||
		!ok || !strings.HasPrefix(reject.Hint(), "Enter a new license key.") {
		t.Errorf("the license file: %s, in force %s, %v", mgr.LoadStatus(), license.EffectiveTier(mgr), mgr.LoadError())
	}
	if res := mgr.Activate(old); res.Success || res.Reason != fnd.ReasonBadSignature {
		t.Errorf("entered again: %+v", res)
	}
	if res := mgr.Activate(current.Key(t, license.TierPro, time.Time{})); !res.Success ||
		license.EffectiveTier(mgr) != license.TierPro {
		t.Errorf("a new key: %+v, in force %s", res, license.EffectiveTier(mgr))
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
