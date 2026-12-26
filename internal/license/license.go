// SPDX-License-Identifier: BUSL-1.1

package license

import (
	"errors"
	"os"
	"time"

	fnd "github.com/MustardSeedNetworks/roots/pkg/license"

	"github.com/MustardSeedNetworks/seed/internal/paths"
)

// The manager, activation state and parsed-license types are the roots
// core's, aliased so Seed callers keep referring to them as license.Manager
// etc. Their Tier fields are plain ints on the wire; convert with license.Tier
// when a Seed tier name is needed (see Tier.String).
type (
	// Manager owns Seed's activation state, trial and device binding.
	Manager = fnd.Manager
	// ActivationState is the persisted activation snapshot GetState returns.
	ActivationState = fnd.ActivationState
	// ActivationResult is returned by Activate/StartTrial/CheckIn.
	ActivationResult = fnd.ActivationResult
	// Verifier checks a license key's signature, product and term.
	Verifier = fnd.Verifier
	// Info is a parsed, validated license token.
	Info = fnd.Info
	// DeviceFingerprint identifies the host a license is bound to.
	DeviceFingerprint = fnd.DeviceFingerprint
)

// NewManager creates a license manager, verifying tokens against the embedded
// production key, rooted where [systemLicenseDir] says. Otherwise it is the
// caller's own ~/.config/seed.
func NewManager() (*Manager, error) {
	return newManager(currentSystemDir())
}

// currentSystemDir is systemLicenseDir for this host and process.
func currentSystemDir() (string, bool) {
	serviceDir, service := paths.ServiceConfigDir()
	return systemLicenseDir(serviceDir, service, os.Geteuid())
}

// systemLicenseDir is the machine-wide directory the license state lives in,
// and whether there is one. On a host with a service install it is the
// service's config directory, so `seed serve` and `seed license`, run by any
// account, read one state (seed#4147). For root on any other host it is the
// system config directory, where root's own config and data already go: sudo
// keeps the caller's HOME on macOS and with -E, and a state under another
// account's home is one the license store refuses (D-SEED-178).
func systemLicenseDir(serviceDir string, service bool, euid int) (string, bool) {
	switch {
	case service:
		return serviceDir, true
	case euid == 0:
		return paths.Resolve(paths.ModeSystem).ConfigDir, true
	}
	return "", false
}

// newManager is NewManager with the directory decision passed in.
func newManager(systemDir string, system bool) (*Manager, error) {
	if system {
		return NewManagerWithDir(systemDir)
	}
	return fnd.NewManager(NewVerifier(), Policy())
}

// NewManagerWithDir creates a license manager that persists state in configDir,
// an absolute directory that must be private to this process's account or the
// service account (see paths.ServiceTrust). Tests use it to isolate activation state
// in a temp directory.
func NewManagerWithDir(configDir string) (*Manager, error) {
	return NewManagerWith(NewVerifier(), configDir)
}

// NewManagerWith is NewManagerWithDir with the verifier passed in.
func NewManagerWith(verifier *Verifier, configDir string) (*Manager, error) {
	return fnd.NewManagerWithDir(verifier, Policy(), configDir, paths.ServiceTrust(configDir))
}

// NewVerifier checks license keys against the embedded production key.
func NewVerifier() *Verifier { return fnd.NewProductionVerifier(Policy()) }

// EffectiveTier is the tier m grants now. Anything short of a live grant is
// Free: no state, an expired licence or trial, another device's state, or state
// that did not load, or no manager at all. The persisted tier records what was once granted, and an
// unverified state carries TierInvalid, which would gate out even Free.
func EffectiveTier(m *Manager) Tier {
	if m == nil {
		return TierFree
	}
	st := m.GetState()
	if st == nil || !m.IsActivated() {
		return TierFree
	}
	return Tier(st.Tier)
}

// HasFeature reports whether m grants feature now. Like [EffectiveTier], it
// grants nothing without a manager.
func HasFeature(m *Manager, feature string) bool {
	return m != nil && m.HasFeature(feature)
}

// Known reports whether m read what this host holds, a license or none, so that
// EffectiveTier is a fact and not a fallback. It is false for a file that could
// not be read, decrypted or verified, and for no manager.
func Known(m *Manager) bool {
	return m != nil && m.LoadStatus().Usable()
}

// Why a licence state grants nothing, for the operator. A state that did not
// load is named by its fnd.LoadStatus instead ("unreadable", "malformed",
// "unverified").
const (
	ReasonExpired      = "expired"
	ReasonTrialExpired = "trialExpired"
	// ReasonTrialStart is a trial whose start is missing or in the future, as
	// when the clock was set back.
	ReasonTrialStart  = "trialStart"
	ReasonOtherDevice = "otherDevice"
	// ReasonWithdrawn is a saved key that is no longer accepted.
	ReasonWithdrawn = string(fnd.ReasonWithdrawn)
	// ReasonNewerVersion is a license that a newer Seed saved, before an update was undone.
	ReasonNewerVersion = "newerVersion"
	// ReasonMisplaced is a license file where Seed used to keep it, with none
	// where Seed reads it now (seed#4408).
	ReasonMisplaced = "misplaced"
	// ReasonMissing is no license at all on a host whose last run had one.
	ReasonMissing = "missing"
	// ReasonUnavailable is a host on which no manager could be built, such as
	// one without a machine ID.
	ReasonUnavailable = "unavailable"
)

// InactiveReason says why m holds a licence state that EffectiveTier does not
// honour, in the order the manager refuses it. It is empty when there is no
// state, which is a fresh install, or when the state is live.
func InactiveReason(m *Manager) string {
	st := m.GetState()
	if status := m.LoadStatus(); !status.Usable() {
		if st != nil && st.IsTrialMode {
			return ReasonTrialStart
		}
		return unusableReason(status, m.LoadError())
	}
	switch {
	case st == nil || m.IsActivated():
		return ""
	case st.IsTrialMode:
		return ReasonTrialExpired
	case !st.ExpiresAt.IsZero() && time.Now().After(st.ExpiresAt):
		return ReasonExpired
	default:
		return ReasonOtherDevice
	}
}

func unusableReason(status fnd.LoadStatus, cause error) string {
	rejected := RejectedFor(cause)
	if rejected == fnd.ReasonWithdrawn {
		return ReasonWithdrawn
	}
	if rejected == fnd.ReasonNewerVersion {
		return ReasonNewerVersion
	}
	return status.String()
}

// RejectedFor is the reason roots gave for err, or empty when it gave none.
func RejectedFor(err error) fnd.Reason {
	if rejected, ok := errors.AsType[*fnd.RejectError](err); ok {
		return rejected.Reason
	}
	return ""
}

// FormatKey returns a signed token trimmed for display.
func FormatKey(key string) string {
	return fnd.FormatKey(key)
}
