package api

// Password recovery for an operator with access to the host: create the
// trigger file in the private recovery directory, read the one-time token the
// daemon writes beside it, and submit it with a new password. foundation's
// recovery owns the trigger and the token; seed owns the write.

import (
	"path/filepath"

	"github.com/MustardSeedNetworks/foundation/pkg/credstore"
	"github.com/MustardSeedNetworks/foundation/pkg/recovery"
	"github.com/MustardSeedNetworks/foundation/pkg/setupcode"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// recoveryDirName is the recovery directory under the data directory. It is
// dedicated: recovery judges everything under it.
const recoveryDirName = "recovery"

// newRecovery prepares the recovery directory under dataDir, with trust read
// from the process token like the setup code's.
func newRecovery(dataDir string) (*recovery.Manager, error) {
	trust, err := credstore.ProcessTrust()
	if err != nil {
		return nil, err
	}
	return recovery.New(filepath.Join(dataDir, recoveryDirName), recovery.DefaultTTL,
		recovery.Options{Trust: trust})
}

// recoveryTokenPath is where the operator reads the token: beside the
// trigger, in the canonical directory foundation resolved.
func recoveryTokenPath(m *recovery.Manager) string {
	return filepath.Join(filepath.Dir(m.TriggerPath()), recovery.TokenName)
}

// pollRecovery turns a trigger file into a token and reports the token still
// outstanding, if any.
func pollRecovery(m *recovery.Manager) (setupcode.Issued, bool) {
	issued, fresh, err := m.Poll()
	if err != nil {
		logging.GetLogger().Warn("Recovery trigger could not be read", "event", "auth.recovery.trigger_failed",
			"error", err)
	}
	if fresh {
		logging.GetLogger().Info("Recovery token issued", "event", "auth.recovery.token_issued",
			"path", issued.Path, "expires_at", issued.ExpiresAt)
	}
	return m.Outstanding()
}
