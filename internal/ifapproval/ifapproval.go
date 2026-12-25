// Package ifapproval is the administrator's approval of which host interfaces
// Seed may send or capture on (D-SEED-128, ADR 0036). The approvals are one
// interface per line, on Windows by its GUID, in a file only the operator can write; the daemon
// reads it on every check, so an approval applies without a restart. The
// mechanism (trust, locking, the root helper's protocol) is roots'
// pkg/ifpolicy; the path, socket, service account and copy are Seed's.
package ifapproval

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"unicode"

	"github.com/MustardSeedNetworks/roots/pkg/ifpolicy"

	"github.com/MustardSeedNetworks/seed/internal/paths"
)

// FileName is the approvals file's name in the operator's directory.
const FileName = "interfaces"

// LinuxDir is the Linux package's root-owned directory for the approvals file.
// It is not /etc/seed: the package gives that directory to the seed account,
// which writes its configuration there, and a file under a directory the
// service account owns is one the service account could swap, so ifpolicy
// (and the root helper) would refuse it.
const LinuxDir = "/etc/seed-policy"

// ServiceAccount is the Linux package's service account, the only peer the
// root helper serves.
const ServiceAccount = "seed"

// SocketPath is where seed-interface-approve.socket listens on Linux.
const SocketPath = "/run/seed-interface-approve.sock"

// SocketUnit is the systemd socket that starts the root helper.
const SocketUnit = "seed-interface-approve.socket"

// Store is where a daemon reads approvals and records new ones: Approve
// records directly when this process may write the file, otherwise through
// the root helper; ifpolicy.ErrNeedsOperator means neither is possible and
// the caller shows Command(name).
type Store struct {
	ifpolicy.Store[string]

	// adapters lists the adapters whose GUIDs the file holds; nil where it holds
	// names.
	adapters func() ([]adapter, error)
	// removeLine takes one line out of the file.
	removeLine func(line string) (ifpolicy.Outcome, error)
}

func newStore(file ifpolicy.Store[string]) Store {
	return Store{Store: file, adapters: hostAdapters(), removeLine: file.Remove}
}

// Product is Seed's approvals file and root helper.
func Product() ifpolicy.Product[string] {
	return ifpolicy.Product[string]{
		Codec:          codec(),
		Path:           DefaultPath(),
		SocketPath:     SocketPath,
		ServiceAccount: ServiceAccount,
	}
}

// DefaultPath is the installed approvals file: LinuxDir on Linux, beside the
// binary on macOS (launchd runs the daemon as root there) and in Seed's
// ProgramData tree on Windows.
func DefaultPath() string {
	switch runtime.GOOS {
	case "windows":
		return filepath.Join(paths.Resolve(paths.ModeSystem).Root, FileName)
	case "darwin":
		return filepath.Join(paths.Resolve(paths.ModeSystem).DataDir, FileName)
	default:
		return filepath.Join(LinuxDir, FileName)
	}
}

// Installed is the installed daemon's store: the root-owned file at
// DefaultPath and, on Linux, the root helper's socket.
func Installed() Store { return newStore(Product().Installed()) }

// Own is a file this process owns, for a daemon run by hand (`seed
// --interface-policy-file`), the browser suites and tests. Whoever writes the
// daemon's command line already decides what it may do.
func Own(path string) Store { return newStore(Product().Own(path)) }

// RecordFromSocket is the Linux package's approval helper: it serves the one
// connection systemd passes on stdin and logs the answer. A refused request is
// answered and logged, not an error, so a bad request leaves no failed unit.
func RecordFromSocket(stdin, stdout *os.File, logger *slog.Logger) error {
	if runtime.GOOS != "linux" {
		return errors.New(
			"record-approval is the Linux package's approval helper; this daemon records approvals itself",
		)
	}
	peer, request, reply, err := Product().ServeHelper(stdin, stdout)
	if err != nil {
		return fmt.Errorf("%w (seed-interface-approve@.service runs this)", err)
	}
	level := slog.LevelInfo
	if !reply.Done() {
		level = slog.LevelWarn
	}
	logger.Log(context.Background(), level, "Interface approval request answered",
		"event", "interface.approval_helper",
		"request", strconv.Quote(request), "uid", peer.UID, "pid", peer.PID,
		"outcome", string(reply.Verdict), "message", reply.Message)
	return nil
}

// Command is the terminal command that does action ("approve" or "remove") for
// the interface called name. It is empty for a name that a terminal could read
// as something else than a name; the operator is then told in words.
func Command(action, name string) string {
	if name == "" || name[0] == '-' || strings.ContainsFunc(name, func(r rune) bool {
		return !plain(r) && !strings.ContainsRune(" ()#:@", r)
	}) {
		return ""
	}
	if strings.ContainsFunc(name, func(r rune) bool { return !plain(r) }) {
		// These are ordinary characters inside double quotes in a Unix shell, in
		// PowerShell and in the command prompt of Windows.
		name = `"` + name + `"`
	}
	return AdminCommand("interface " + action + " " + name)
}

func plain(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("-_.", r)
}

// ReplaceUpdateSettings tells the operator how to write a fresh update.json.
// It works on a file Seed cannot read, such as one from before update modes,
// because configuring a mode does not read the old file; the old source is
// not carried over, so a mirror install names it again.
func ReplaceUpdateSettings() string {
	return "run " + AdminCommand("update --mode check") +
		" (add --source <dir or URL> if this install updates from a mirror)"
}

// AdminCommand is the seed command line run as the administrator account:
// with sudo, or as-is from an elevated prompt on Windows.
func AdminCommand(args string) string {
	if runtime.GOOS == "windows" {
		return "seed " + args
	}
	return "sudo seed " + args
}

// HelperHint is the extra step on a Linux package whose helper socket is
// off; empty where there is no helper.
func HelperHint() string {
	if runtime.GOOS != "linux" {
		return ""
	}
	return "sudo systemctl enable --now " + SocketUnit
}
