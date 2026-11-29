package api

// Password recovery for an operator with access to the host: create the
// trigger file in the private recovery directory, read the one-time token the
// daemon writes beside it, and submit it with a new password. foundation's
// recovery owns the trigger and the token; seed owns the write.

import (
	"path/filepath"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/credstore"
	"github.com/MustardSeedNetworks/foundation/pkg/recovery"
	"github.com/MustardSeedNetworks/foundation/pkg/setupcode"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// recoveryDirName is the recovery directory under the data directory. It is
// dedicated: recovery judges everything under it.
const recoveryDirName = "recovery"

// recoveryState is the recovery manager plus the window it last opened, which
// the status endpoint reports. foundation's manager keeps the token itself.
type recoveryState struct {
	manager *recovery.Manager

	mu     sync.Mutex
	window setupcode.Issued
}

// newRecoveryState prepares the recovery directory under dataDir, with trust
// read from the process token like the setup code's.
func newRecoveryState(dataDir string) (*recoveryState, error) {
	trust, err := credstore.ProcessTrust()
	if err != nil {
		return nil, err
	}
	manager, err := recovery.New(filepath.Join(dataDir, recoveryDirName), recovery.DefaultTTL,
		recovery.Options{Trust: trust})
	if err != nil {
		return nil, err
	}
	return &recoveryState{manager: manager}, nil
}

// tokenPath is where the operator reads the token: beside the trigger, in the
// canonical directory foundation resolved.
func (r *recoveryState) tokenPath() string {
	return filepath.Join(filepath.Dir(r.manager.TriggerPath()), recovery.TokenName)
}

// poll turns a trigger file into a token and reports the open window, if any.
func (r *recoveryState) poll() (setupcode.Issued, bool) {
	issued, fresh, err := r.manager.Poll()
	r.mu.Lock()
	defer r.mu.Unlock()
	if err != nil {
		logging.GetLogger().Warn("Recovery trigger could not be read", "event", "auth.recovery.trigger_failed",
			"error", err)
	}
	if fresh {
		r.window = issued
		logging.GetLogger().Info("Recovery token issued", "event", "auth.recovery.token_issued",
			"path", issued.Path, "expires_at", issued.ExpiresAt)
	}
	return r.window, !r.window.ExpiresAt.IsZero() && time.Now().Before(r.window.ExpiresAt)
}

// closeWindow forgets the window once its token is spent.
func (r *recoveryState) closeWindow() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.window = setupcode.Issued{}
}
