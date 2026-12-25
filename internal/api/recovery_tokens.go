package api

// Password recovery for an operator with access to the host: create the
// trigger file in the private recovery directory, read the one-time token the
// daemon writes beside it, and submit it with a new password. roots'
// recovery owns the trigger and the token; seed owns the write.

import (
	"path/filepath"

	"github.com/MustardSeedNetworks/roots/pkg/recovery"
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"

	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/paths"
)

// recoveryDirName is the recovery directory under the data directory. It is
// dedicated: recovery judges everything under it.
const recoveryDirName = "recovery"

// OneTimeCodeFiles are the files under dataDir that hold a setup code or a
// recovery token while it is valid.
func OneTimeCodeFiles(dataDir string) []string {
	return []string{
		filepath.Join(SetupCodeDir(dataDir), setupcode.DefaultFileName),
		filepath.Join(dataDir, recoveryDirName, recovery.TokenName),
	}
}

// newRecovery prepares the recovery directory under dataDir, with the
// setup code's trust.
func newRecovery(dataDir string) (*recovery.Manager, error) {
	return recovery.New(filepath.Join(dataDir, recoveryDirName), recovery.DefaultTTL,
		recovery.Options{Trust: paths.ProcessTrust(dataDir)})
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
