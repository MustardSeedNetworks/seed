//go:build !linux

package ifapproval

import (
	"errors"
	"log/slog"
	"os"
)

// platformHelper is nil: the macOS (launchd) and Windows (SYSTEM) daemons
// own the approvals file and write it themselves.
func platformHelper() sender { return nil }

// RecordFromSocket exists only on Linux, where the package runs the daemon as
// the unprivileged seed account. Elsewhere the daemon writes the file itself.
func RecordFromSocket(_, _ *os.File, _ *slog.Logger) error {
	return errors.New("record-approval is the Linux package's approval helper; this daemon records approvals itself")
}
