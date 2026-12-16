// Package ifapproval is the administrator's approval of which host interfaces
// Seed may send or capture on (D-SEED-128, ADR 0036). The approvals are one
// interface name per line in a file only the operator can write; the daemon
// reads it on every check, so an approval applies without a restart. The
// mechanism (trust, locking, the root helper's protocol) is foundation's
// pkg/ifpolicy; the path, socket, service account and copy are Seed's.
package ifapproval

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/MustardSeedNetworks/foundation/pkg/ifpolicy"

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

// ErrNeedsOperator means this daemon cannot record an approval: it does not
// own the approvals file and no root helper answered. Command is what the
// operator runs instead.
var ErrNeedsOperator = errors.New("this daemon cannot record interface approvals")

// RefusedError is the root helper's refusal of one approval.
type RefusedError struct {
	Reply ifpolicy.Reply
}

func (e *RefusedError) Error() string {
	return fmt.Sprintf("interface approval helper refused (%s): %s", e.Reply.Verdict, e.Reply.Message)
}

// sender records one request through the root helper.
type sender func(context.Context, ifpolicy.Request[string]) (ifpolicy.Reply, error)

// Store is where a daemon reads approvals and records new ones.
type Store struct {
	file ifpolicy.File[string]
	// helper records for a daemon that cannot write file: the root helper
	// on the Linux package; nil elsewhere.
	helper sender
}

// DefaultPath is the installed approvals file: LinuxDir on Linux, beside the
// binary on macOS (launchd runs the daemon as root there) and in Seed's
// ProgramData tree on Windows.
func DefaultPath() string {
	switch runtime.GOOS {
	case "windows":
		return filepath.Join(paths.Resolve(paths.ModeSystem).Root, FileName)
	case "darwin":
		return filepath.Join("/usr/local/seed", FileName)
	default:
		return filepath.Join(LinuxDir, FileName)
	}
}

// Installed is the installed daemon's store: the root-owned file at
// DefaultPath and, on Linux, the root helper's socket.
func Installed() Store {
	return Store{
		file:   newFile(DefaultPath(), ifpolicy.OperatorTrust()),
		helper: platformHelper(),
	}
}

// Own is a file this process owns, for a daemon run by hand (`seed
// --interface-policy-file`), the browser suites and tests. Whoever writes the
// daemon's command line already decides what it may do.
func Own(path string) Store {
	return Store{file: newFile(path, ifpolicy.ProcessTrust())}
}

func newFile(path string, trust ifpolicy.Trust) ifpolicy.File[string] {
	return ifpolicy.File[string]{Path: path, Trust: trust, Codec: ifpolicy.Names{}}
}

// Path is the approvals file; "" for the zero Store.
func (s Store) Path() string { return s.file.Path }

// Approved reads the approved interface names. A file that does not exist
// approves nothing.
func (s Store) Approved() ([]string, error) {
	return s.file.Load()
}

// IsApproved reports whether name is approved now.
func (s Store) IsApproved(name string) (bool, error) {
	names, err := s.Approved()
	if err != nil {
		return false, err
	}
	return slices.Contains(names, name), nil
}

// Approve records name: directly when this process may write the file,
// otherwise through the root helper. ErrNeedsOperator means neither is
// possible; the caller shows Command(name).
func (s Store) Approve(ctx context.Context, name string) (ifpolicy.Outcome, error) {
	if s.Writable() {
		return s.file.Add(name)
	}
	if s.helper == nil {
		return "", ErrNeedsOperator
	}
	reply, err := s.helper(ctx, ifpolicy.Request[string]{Verb: ifpolicy.VerbAdd, Entry: name})
	if errors.Is(err, ifpolicy.ErrUnavailable) {
		return "", fmt.Errorf("%w: %w", ErrNeedsOperator, err)
	}
	if err != nil {
		return "", err
	}
	if !reply.Done() {
		return "", &RefusedError{Reply: reply}
	}
	return ifpolicy.Outcome(reply.Verdict), nil
}

// Writable reports whether this process may edit the file itself: root (or
// the Windows administrator) for the installed file.
func (s Store) Writable() bool { return ifpolicy.CanWrite(s.file.Trust) }

// Remove withdraws an approval; it wraps ifpolicy.ErrAbsent when name was
// not approved. Only a process that may write the file removes.
func (s Store) Remove(name string) (ifpolicy.Outcome, error) {
	return s.file.Remove(name)
}

// Command is the terminal command that approves name on this host.
func Command(name string) string {
	return AdminCommand("interface approve " + name)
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
