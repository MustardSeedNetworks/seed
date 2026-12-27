package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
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
		lacks      string
	}{
		{
			name:       "live Pro licence",
			exp:        time.Now().Add(24 * time.Hour),
			deviceHash: fp.Hash(),
			want: []string{
				"Tier:        Pro\n",
				"Features:",
				"Warning:     The license ends on ",
				" UTC, in less than a day.\n",
				"<KEY>` and restart Seed.\n",
			},
		},
		{
			name:       "Pro licence with more than 30 days left",
			exp:        time.Now().Add(31 * 24 * time.Hour),
			deviceHash: fp.Hash(),
			want:       []string{"Tier:        Pro\n", "Features:"},
			lacks:      "Warning:",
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
			want: []string{
				"Tier:        Free (the Pro license is not in force)\n", "Reason:      expired on ",
				"features of the Free edition still work", " UTC\n",
				"To renew, contact ", "`seed license activate -k <KEY>` and restart Seed.",
			},
			lacks: "trial",
		},
		{
			name:       "Pro licence for another device",
			deviceHash: "another-device",
			want: []string{
				"Tier:        Free (the Pro license is not in force)\n",
				"cannot be opened on this computer",
			},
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
			if tc.lacks != "" && strings.Contains(out.String(), tc.lacks) {
				t.Errorf("output has %q:\n%s", tc.lacks, out.String())
			}
		})
	}
}

// TestLicenseStatusOfAKeyOfAnEarlierSigningKey: the same key again would not help.
func TestLicenseStatusOfAKeyOfAnEarlierSigningKey(t *testing.T) {
	t.Parallel()
	earlier, dir := licensetest.NewIssuer(t), t.TempDir()
	if res := earlier.Manager(t, dir).Activate(earlier.Key(t, license.TierPro, time.Time{})); !res.Success {
		t.Fatalf("Activate = %+v", res)
	}
	var out bytes.Buffer
	writeLicenseStatus(&out, io.Discard, licensetest.NewIssuer(t).Manager(t, dir), false)
	for _, want := range []string{"Free (license state is unverified)", "Next step:   Enter a new license key.", "activate -k"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

// TestLicenseStatusOfATrial: the days are rounded up, and Pro works to the
// trial's last hour.
func TestLicenseStatusOfATrial(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		left time.Duration
		want string
	}{
		"over a day": {25 * time.Hour, "Tier:        Trial (Pro features)\nDays left:   2 of 14\n"},
		"last day":   {23 * time.Hour, "Tier:        Trial (Pro features)\nDays left:   less than a day\n"},
		"ended":      {-time.Hour, "Tier:        Free (the trial has ended)\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fp, err := fnd.GenerateFingerprint()
			if err != nil {
				t.Fatalf("fingerprint: %v", err)
			}
			dir := t.TempDir()
			licensetest.WriteState(t, dir, license.ActivationState{
				DeviceHash:     fp.Hash(),
				TrialStartedAt: time.Now().AddDate(0, 0, -license.TrialDays).Add(tc.left),
				IsTrialMode:    true,
			})
			mgr, err := license.NewManagerWithDir(dir)
			if err != nil {
				t.Fatalf("license manager: %v", err)
			}
			var out bytes.Buffer
			writeLicenseStatus(&out, io.Discard, mgr, false)
			if !strings.HasPrefix(out.String(), tc.want) {
				t.Errorf("got:\n%swant:\n%s", out.String(), tc.want)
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
	mgr, err := license.NewManagerWithDir(t.TempDir())
	if err != nil {
		t.Fatalf("NewManagerWithDir: %v", err)
	}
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
		if got := activationFailure("Activation", mgr, &tt.res); got != tt.want {
			t.Errorf("activationFailure = %q, want %q", got, tt.want)
		}
	}
}

// State that cannot be read prints its reason, which names the path and what
// is wrong with it, and the fix (D-SEED-178). Neither status nor a refused
// trial suggests re-entering the key, which cannot help.
func TestLicenseUnreadableStateNamesTheFix(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		dir   func(t *testing.T) string
		wants []string
	}{
		{
			"a linked directory",
			linkedLicenseDir,
			[]string{"license config directory: ", "is a link", "Fix the path named above"},
		},
		{
			"a license path that is no file",
			directoryAtLicensePath,
			[]string{"open license file: ", "is not a regular file", "Fix the path named above"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			mgr, err := license.NewManagerWithDir(tc.dir(t))
			if err != nil {
				t.Fatalf("NewManagerWithDir: %v", err)
			}
			var status bytes.Buffer
			writeLicenseStatus(&status, io.Discard, mgr, false)
			checkUnreadableOutput(t, status.String(), tc.wants)
			checkUnreadableOutput(t, activationFailure("Trial", mgr, mgr.StartTrial()), tc.wants)
		})
	}
}

// linkedLicenseDir is a license directory that is a link, which the store
// refuses like a directory another account owns.
func linkedLicenseDir(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the tests run as an administrator there, whose links are trusted like root's on Linux")
	}
	link := filepath.Join(t.TempDir(), "seed")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	return link
}

// directoryAtLicensePath is a license directory whose state file is a directory.
func directoryAtLicensePath(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(licensetest.Path(dir), 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	return dir
}

func checkUnreadableOutput(t *testing.T, out string, wants []string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(out, w) {
			t.Errorf("output lacks %q:\n%s", w, out)
		}
	}
	if strings.Contains(strings.ToLower(out), "re-enter") {
		t.Errorf("output suggests re-entering the key:\n%s", out)
	}
}

// TestLicenseStatusNamesAMisplacedFile pins seed#4408 on the CLI.
func TestLicenseStatusNamesAMisplacedFile(t *testing.T) {
	t.Parallel()
	const file = "/var/lib/seed/.config/seed/.license"
	var out bytes.Buffer
	writeMisplacedLicense(&out, &license.Problem{
		Reason:  license.ReasonMisplaced,
		File:    file,
		Command: "sudo -u seed seed license move --from " + file,
	})
	for _, want := range []string{"Tier:        Free", file, "`sudo -u seed seed license move", "restart Seed"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestStatusSaysWhyLicensingCouldNotStart(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	writeNoLicensing(&out, errors.New("this host has no identity"))
	for _, want := range []string{"Tier:        Free", "this host has no identity", "restart Seed"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the status lacks %q:\n%s", want, out.String())
		}
	}
}

// A wrong clock is named as such, and not with a request for a key alone.
func TestLicenseStatusOfATrialThatHasNotBegun(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	licensetest.WriteState(t, dir, license.ActivationState{
		TrialStartedAt: time.Now().Add(24 * time.Hour), IsTrialMode: true,
	})
	mgr, err := license.NewManagerWithDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	writeLicenseStatus(&out, &out, mgr, false)
	for _, want := range []string{"Tier:        Free", "no valid start date", "Set the date and time", "restart Seed"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the status lacks %q:\n%s", want, out.String())
		}
	}
}

func TestLicenseStatusOfAWithdrawnKey(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	writeWithdrawnLicense(&out)
	for _, want := range []string{"Tier:        Free", "no longer valid", "new key", "seed license activate"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the status lacks %q:\n%s", want, out.String())
		}
	}
}

// On a host without an identity to bind a license to, the status says how to
// give it one.
func TestStatusSaysHowToGiveTheHostAnIdentity(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	writeNoLicensing(&out, &fnd.RejectError{Reason: fnd.ReasonNoMachineID, Message: "no machine ID"})
	if !strings.Contains(out.String(), "systemd-machine-id-setup") {
		t.Errorf("the status has no fix:\n%s", out.String())
	}
}
