package api

// The first-run setup code proves the caller can read the host's data
// directory. roots' setupcode writes it to a 0600 file in a private
// directory of its own and never sends it over HTTP: setup/status answers any
// network peer, so a code served there would let whoever reached the port
// first claim admin. A cross-site form cannot read the file either.

import (
	"errors"
	"path/filepath"

	"github.com/MustardSeedNetworks/roots/pkg/credstore"
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// setupCodeDir is the setup code's directory under the data directory.
// setupcode judges everything under its directory, so it gets its own.
const setupCodeDir = "setup"

// newSetupCodes prepares the setup-code manager under dataDir. The directory
// trust comes from the process token, so the service (LocalSystem) and a
// foreground run as a user are judged the way each actually runs.
func newSetupCodes(dataDir string) (*setupcode.Manager, error) {
	trust, err := credstore.ProcessTrust()
	if err != nil {
		return nil, err
	}
	return setupcode.New(SetupCodeDir(dataDir), setupcode.DefaultTTL,
		setupcode.Options{Trust: trust})
}

// SetupCodeDir is where the daemon running over dataDir keeps its setup code,
// which the installer verbs read and reset.
func SetupCodeDir(dataDir string) string {
	return filepath.Join(dataDir, setupCodeDir)
}

// errNoSetupCodes means the setup code directory could not be prepared at
// startup; the startup log names why.
var errNoSetupCodes = errors.New("the setup code directory could not be prepared at startup")

// setupCode returns the outstanding setup code, issuing one when there is none
// and logging where the operator reads it. A code expires after
// setupcode.DefaultTTL; the next setup-status request issues a fresh one, so an
// expired code never needs a restart. A code that cannot be written is logged
// and returned as an error rather than ending the daemon.
func (s *Server) setupCode() (setupcode.Issued, error) {
	if s.setupCodes == nil {
		return setupcode.Issued{}, errNoSetupCodes
	}
	if issued, live := s.setupCodes.Outstanding(); live {
		return issued, nil
	}
	issued, err := s.setupCodes.Issue()
	if err != nil {
		logging.GetLogger().Error("Failed to write the setup code; setup cannot complete",
			"event", "auth.setup.code_failed", "error", err)
		return setupcode.Issued{}, err
	}
	logging.GetLogger().Info("Setup pending: enter the setup code from this file in the setup wizard",
		"event", "auth.setup.code_issued", "path", issued.Path, "expires_at", issued.ExpiresAt)
	return issued, nil
}
