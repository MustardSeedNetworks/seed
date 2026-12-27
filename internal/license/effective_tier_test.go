// SPDX-License-Identifier: BUSL-1.1

package license_test

import (
	"bytes"
	"encoding/base64"
	"os"
	"testing"
	"testing/synctest"
	"time"

	fnd "github.com/MustardSeedNetworks/roots/pkg/license"

	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/license/licensetest"
)

// stateCase is one licence file on disk and what Seed must make of it.
type stateCase struct {
	name       string
	write      func(t *testing.T, dir string)
	wantStatus fnd.LoadStatus
	wantTier   license.Tier
	wantReason string
	wantTrial  bool
}

// TestStateOnDiskFailsClosed pins D-SEED-13: only a fresh install may start a
// trial, and a licence file that is damaged, forged or spent grants Free and
// survives the trial attempt untouched.
func TestStateOnDiskFailsClosed(t *testing.T) {
	t.Parallel()

	tests := []stateCase{
		{
			name:       "absent state is a fresh install and may start the trial",
			write:      func(*testing.T, string) {},
			wantStatus: fnd.StatusMissing,
			wantTier:   license.TierFree,
			wantTrial:  true,
		},
		{
			name:       "unreadable state is Free and keeps its file",
			write:      writeDirectory,
			wantStatus: fnd.StatusUnreadable,
			wantTier:   license.TierFree,
			wantReason: fnd.StatusUnreadable.String(),
		},
		{
			name:       "malformed state is Free and keeps its file",
			write:      writeGarbage,
			wantStatus: fnd.StatusMalformed,
			wantTier:   license.TierFree,
			wantReason: fnd.StatusMalformed.String(),
		},
		{
			name:       "a Pro state no signature backs is Free, not below it",
			write:      writeUnbackedPro,
			wantStatus: fnd.StatusUnverified,
			wantTier:   license.TierFree,
			wantReason: fnd.StatusUnverified.String(),
		},
		{
			name:       "an expired trial is Free and cannot start another",
			write:      writeTrial(license.TrialDays + 1),
			wantStatus: fnd.StatusLoaded,
			wantTier:   license.TierFree,
			wantReason: license.ReasonTrialExpired,
		},
		{
			name:       "a trial that has not begun is Free and cannot start another",
			write:      writeTrial(-1),
			wantStatus: fnd.StatusUnverified,
			wantTier:   license.TierFree,
			wantReason: license.ReasonTrialStart,
		},
		{
			name: "a trial without a start is Free and cannot start another",
			write: func(t *testing.T, dir string) {
				t.Helper()
				licensetest.WriteState(t, dir, license.ActivationState{DeviceHash: thisDevice(t), IsTrialMode: true})
			},
			wantStatus: fnd.StatusUnverified,
			wantTier:   license.TierFree,
			wantReason: license.ReasonTrialStart,
		},
		{
			name:       "a trial sealed on another device is not a trial with a wrong start",
			write:      writeForeignTrial,
			wantStatus: fnd.StatusMalformed,
			wantTier:   license.TierFree,
			wantReason: fnd.StatusMalformed.String(),
		},
		{
			name:       "a live trial grants Pro",
			write:      writeTrial(1),
			wantStatus: fnd.StatusLoaded,
			wantTier:   license.TierPro,
			wantTrial:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			checkStateOnDisk(t, tc)
		})
	}
}

// TestTheTrialGoesOnOnceTheClockIsRight starts a trial, loads it on a clock that
// is a day behind and then on the right one: it is the same trial.
func TestTheTrialGoesOnOnceTheClockIsRight(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	at := func(after time.Duration, do func(*testing.T, *license.Manager)) {
		synctest.Test(t, func(t *testing.T) {
			time.Sleep(after)
			mgr, err := license.NewManagerWithDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			do(t, mgr)
		})
	}
	const day = 24 * time.Hour

	at(day, func(t *testing.T, m *license.Manager) {
		if res := m.StartTrial(); !res.Success {
			t.Fatal(res.Message)
		}
	})
	at(0, func(t *testing.T, m *license.Manager) {
		if got := license.InactiveReason(m); got != license.ReasonTrialStart {
			t.Errorf("reason %q, want %q", got, license.ReasonTrialStart)
		}
		if res := m.StartTrial(); res.Success {
			t.Errorf("another trial started: %+v", res)
		}
	})
	at(3*day, func(t *testing.T, m *license.Manager) {
		if got := m.TrialDaysRemaining(); got != license.TrialDays-2 || !m.IsActivated() {
			t.Errorf("%d days left, in force %v; want %d", got, m.IsActivated(), license.TrialDays-2)
		}
	})
}

func checkStateOnDisk(t *testing.T, tc stateCase) {
	t.Helper()
	dir := t.TempDir()
	tc.write(t, dir)
	before := snapshot(t, licensetest.Path(dir))

	mgr, err := license.NewManagerWithDir(dir)
	if err != nil {
		t.Fatalf("NewManagerWithDir: %v", err)
	}
	if got := mgr.LoadStatus(); got != tc.wantStatus {
		t.Fatalf("LoadStatus = %s, want %s (%v)", got, tc.wantStatus, mgr.LoadError())
	}
	if got := license.EffectiveTier(mgr); got != tc.wantTier {
		t.Errorf("EffectiveTier = %s, want %s", got, tc.wantTier)
	}
	if got := license.InactiveReason(mgr); got != tc.wantReason {
		t.Errorf("InactiveReason = %q, want %q", got, tc.wantReason)
	}

	res := mgr.StartTrial()
	if res.Success != tc.wantTrial {
		t.Fatalf("StartTrial success = %t, want %t (%s)", res.Success, tc.wantTrial, res.Message)
	}
	if tc.wantTrial {
		if got := license.EffectiveTier(mgr); got != license.TierPro {
			t.Errorf("EffectiveTier after trial = %s, want Pro", got)
		}
		return
	}
	if after := snapshot(t, licensetest.Path(dir)); !bytes.Equal(before, after) {
		t.Error("a refused trial rewrote the licence file")
	}
	if got := license.EffectiveTier(mgr); got != license.TierFree {
		t.Errorf("EffectiveTier after refused trial = %s, want Free", got)
	}
}

// writeDirectory leaves a directory where the file belongs, which opens but
// cannot be read, whoever the test runs as.
func writeDirectory(t *testing.T, dir string) {
	t.Helper()
	if err := os.Mkdir(licensetest.Path(dir), 0o700); err != nil {
		t.Fatal(err)
	}
}

func writeGarbage(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(licensetest.Path(dir), []byte("not a licence"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeUnbackedPro(t *testing.T, dir string) {
	t.Helper()
	licensetest.WriteState(t, dir, license.ActivationState{
		DeviceHash: thisDevice(t),
		Tier:       int(license.TierPro),
		Features:   license.FeaturesForTier(license.TierPro),
	})
}

// writeTrial seals a trial on this device that started daysAgo days ago.
func writeTrial(daysAgo int) func(t *testing.T, dir string) {
	return func(t *testing.T, dir string) {
		t.Helper()
		licensetest.WriteState(t, dir, license.ActivationState{
			DeviceHash:     thisDevice(t),
			Tier:           int(license.TierPro),
			TrialStartedAt: time.Now().AddDate(0, 0, -daysAgo),
			IsTrialMode:    true,
		})
	}
}

// writeForeignTrial leaves a sealed trial that this device's key does not open.
func writeForeignTrial(t *testing.T, dir string) {
	t.Helper()
	writeTrial(-1)(t, dir)
	path := licensetest.Path(dir)
	sealed, err := base64.StdEncoding.DecodeString(string(snapshot(t, path)))
	if err != nil {
		t.Fatal(err)
	}
	sealed[len(sealed)-1] ^= 1
	if err = os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(sealed)), 0o600); err != nil {
		t.Fatal(err)
	}
}

func thisDevice(t *testing.T) string {
	t.Helper()
	fp, err := fnd.GenerateFingerprint()
	if err != nil {
		t.Fatalf("fingerprint: %v", err)
	}
	return fp.Hash()
}

// snapshot returns the licence file's bytes, a marker for a directory, or nil
// when nothing is there.
func snapshot(t *testing.T, path string) []byte {
	t.Helper()
	info, statErr := os.Stat(path)
	if os.IsNotExist(statErr) {
		return nil
	}
	if statErr != nil {
		t.Fatalf("stat %s: %v", path, statErr)
	}
	if info.IsDir() {
		return []byte("<dir>")
	}
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("read %s: %v", path, readErr)
	}
	return data
}
