package main

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	fnd "github.com/MustardSeedNetworks/roots/pkg/license"

	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/license/licensetest"
)

// TestLicenseStatusNamesOnlyTheLiveTier pins seed#2704 on the CLI: a paid
// licence that has expired or belongs to another device grants Free, and
// `seed license status` must say so instead of printing the tier it held.
// A perpetual key has no expiry and prints "never", not the zero date
// (seed#4146).
func TestLicenseStatusNamesOnlyTheLiveTier(t *testing.T) {
	t.Parallel()

	fp, err := fnd.GenerateFingerprint()
	if err != nil {
		t.Fatalf("fingerprint: %v", err)
	}

	tests := []struct {
		name       string
		exp        time.Time
		deviceHash string
		want       []string
	}{
		{
			name:       "live Pro licence",
			exp:        time.Now().Add(24 * time.Hour),
			deviceHash: fp.Hash(),
			want:       []string{"Tier:        Pro\n", "Features:"},
		},
		{
			name:       "perpetual Pro licence",
			deviceHash: fp.Hash(),
			want:       []string{"Tier:        Pro\n", "Expires:     never\n"},
		},
		{
			name:       "expired Pro licence",
			exp:        time.Now().Add(-time.Hour),
			deviceHash: fp.Hash(),
			want:       []string{"Tier:        Free (the Pro license is not in force)\n", "Reason:      expired "},
		},
		{
			name:       "Pro licence for another device",
			deviceHash: "another-device",
			want:       []string{"Tier:        Free (the Pro license is not in force)\n", "another device"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var out bytes.Buffer
			writeLicenseStatus(
				&out,
				io.Discard,
				licensetest.PaidManager(t, license.TierPro, tc.exp, tc.deviceHash),
				false,
			)
			for _, w := range tc.want {
				if !strings.Contains(out.String(), w) {
					t.Errorf("output lacks %q:\n%s", w, out.String())
				}
			}
		})
	}
}

// The key is a credential (seed#4145): status names it by a short ID and
// prints it only on --show-token, with a warning on the other stream.
func TestLicenseStatusPrintsTheKeyOnlyWhenAsked(t *testing.T) {
	t.Parallel()

	fp, err := fnd.GenerateFingerprint()
	if err != nil {
		t.Fatalf("fingerprint: %v", err)
	}
	mgr := licensetest.PaidManager(t, license.TierPro, time.Now().Add(24*time.Hour), fp.Hash())
	key := license.FormatKey(mgr.GetState().LicenseKey)

	for _, tc := range []struct {
		name      string
		showToken bool
	}{
		{"default", false},
		{"show-token", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var out, warn bytes.Buffer
			writeLicenseStatus(&out, &warn, mgr, tc.showToken)

			if !strings.Contains(out.String(), "Key ID:      "+keyID(key)+"\n") {
				t.Errorf("output lacks the key ID:\n%s", out.String())
			}
			if got := strings.Contains(out.String(), key); got != tc.showToken {
				t.Errorf("output contains the key = %v, want %v:\n%s", got, tc.showToken, out.String())
			}
			if got := strings.Contains(warn.String(), "credential"); got != tc.showToken {
				t.Errorf("warning written = %v, want %v: %q", got, tc.showToken, warn.String())
			}
			if strings.Contains(warn.String(), key) {
				t.Error("the warning stream carries the key")
			}
		})
	}
}

// A refused key prints roots' typed reason and, when it has one, the
// next step on its own line.
func TestActivationFailure(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		res  license.ActivationResult
		want string
	}{
		{
			license.ActivationResult{Message: "The key is for another product.", Hint: "Use the key issued for Seed."},
			"Activation failed: The key is for another product.\nNext step: Use the key issued for Seed.",
		},
		{license.ActivationResult{Message: "Already active."}, "Activation failed: Already active."},
	} {
		if got := activationFailure("Activation", &tt.res); got != tt.want {
			t.Errorf("activationFailure = %q, want %q", got, tt.want)
		}
	}
}
