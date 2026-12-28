// SPDX-License-Identifier: BUSL-1.1

package license

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	fnd "github.com/MustardSeedNetworks/roots/pkg/license"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"

	"github.com/MustardSeedNetworks/seed/internal/paths"
)

const (
	verbActivate = "activate -k <KEY>"
	verbStatus   = "status"
	verbMove     = "move"
)

// Store is where this host's license state lives, and where earlier releases
// kept it.
type Store struct {
	dir    string
	system bool
	former []string
}

// DefaultStore is the store [NewManager] opens.
func DefaultStore() (Store, error) {
	home, homeErr := os.UserHomeDir()
	dir, system := currentSystemDir()
	if !system {
		if homeErr != nil {
			return Store{}, fmt.Errorf("locate the per-user config directory: %w", homeErr)
		}
		return StoreAt(perUserDir(home)), nil
	}
	return Store{dir: dir, system: true, former: formerDirs(dir, home, paths.ServiceAccountHome())}, nil
}

// StoreAt is a store in dir alone, with no earlier place.
func StoreAt(dir string) Store {
	return Store{dir: dir}
}

// perUserDir is where a release before 0.304.0 kept the license, under the
// home of the account that ran it (seed#4314).
func perUserDir(home string) string {
	return filepath.Join(home, ".config", Policy().ConfigSubdir)
}

func formerDirs(dir string, homes ...string) []string {
	var dirs []string
	for _, home := range homes {
		if former := perUserDir(home); home != "" && former != dir && !slices.Contains(dirs, former) {
			dirs = append(dirs, former)
		}
	}
	return dirs
}

func stateFile(dir string) string {
	return filepath.Join(dir, Policy().LicenseFileName)
}

// Problem is a stored license that grants nothing, with its fix.
type Problem struct {
	// Reason is an [InactiveReason], [ReasonMisplaced], [ReasonMissing] or
	// [ReasonUnavailable].
	Reason string
	// File is the license file the problem is about, if it is about one.
	File string
	// Cause is why the file could not be used, when it could not.
	Cause error
	// Command is the seed command to run on this host. For a file that cannot
	// be read it prints the reason, because no seed command can repair that.
	Command string
}

// NextStep is the fix as one line for a log or a terminal.
func (p *Problem) NextStep() string {
	switch p.Reason {
	case fnd.StatusUnreadable.String(), ReasonNewerVersion:
		return UnreadableStep(p.Cause)
	case ReasonUnavailable:
		return cmp.Or(RejectedFor(p.Cause).Hint(), "fix the error, then restart Seed")
	case ReasonTrialStart:
		return "set the date and time of this computer, then restart Seed; if that does not help, run `" +
			p.Command + "`, then restart Seed"
	case ReasonWithdrawn:
		return "contact Mustard Seed Networks for a new key, run `" + p.Command + "`, then restart Seed"
	}
	return "run `" + p.Command + "`, then restart Seed"
}

// HostStep is the fix as the UI shows it.
func (p *Problem) HostStep() *securedir.HostStep {
	shell := securedir.ShellPOSIX
	if runtime.GOOS == "windows" {
		shell = securedir.ShellPowerShellAdmin
	}
	return &securedir.HostStep{File: p.File, Command: p.Command, Shell: shell}
}

// Diagnose says why m, opened on this store, grants less than the files on
// disk suggest. It is nil for a live license and for a host that never had one.
func (s Store) Diagnose(m *Manager) *Problem {
	if m.LoadStatus() == fnd.StatusMissing {
		if file, found := s.formerFile(); found {
			return &Problem{
				Reason:  ReasonMisplaced,
				File:    file,
				Command: s.command(verbMove + " --from " + quoteArg(file)),
			}
		}
		return nil
	}
	reason := InactiveReason(m)
	if reason == "" {
		return nil
	}
	verb := verbActivate
	if reason == fnd.StatusUnreadable.String() {
		verb = verbStatus
	}
	return &Problem{Reason: reason, File: stateFile(s.dir), Cause: m.LoadError(), Command: s.command(verb)}
}

// Unavailable is the problem of a host on which no manager could be built.
func (s Store) Unavailable(cause error) *Problem {
	return &Problem{Reason: ReasonUnavailable, Cause: cause, Command: s.command(verbStatus)}
}

// Missing is the problem of a host that ran licensed and now has no license.
func (s Store) Missing() *Problem {
	return &Problem{Reason: ReasonMissing, File: stateFile(s.dir), Command: s.command(verbActivate)}
}

func (s Store) formerFile() (string, bool) {
	for _, dir := range s.former {
		if _, err := os.Lstat(stateFile(dir)); err == nil {
			return stateFile(dir), true
		}
	}
	return "", false
}

// command is `seed license <verb>` as this host's administrator runs it: as
// the account that owns a machine-wide store, which is the only one that may
// write there (seed#4147).
func (s Store) command(verb string) string {
	cmd := "seed license " + verb
	if !s.system || runtime.GOOS == "windows" {
		return cmd
	}
	if owner, err := DirOwner(s.dir); err == nil && owner.UID != 0 {
		return "sudo -u " + owner.Name + " " + cmd
	}
	return "sudo " + cmd
}

// quoteArg quotes a path for a POSIX shell or PowerShell when it needs it.
func quoteArg(path string) string {
	if strings.ContainsAny(path, " '()&;") {
		return `"` + path + `"`
	}
	return path
}

// Move brings a license file from where Seed used to keep it into the store,
// and returns the file it moved. An empty from is the earlier place the store
// knows. The old file is removed only once the new one grants what it did.
func (s Store) Move(from string) (string, error) {
	if from == "" {
		found, ok := s.formerFile()
		if !ok {
			return "", errors.New("there is no license file in a place Seed used to keep it")
		}
		from = found
	}
	if filepath.Base(from) != Policy().LicenseFileName {
		return "", fmt.Errorf("%s is not a Seed license file: its name must be %s", from, Policy().LicenseFileName)
	}
	from, err := filepath.Abs(from)
	if err != nil {
		return "", fmt.Errorf("resolve the license file: %w", err)
	}

	current, err := NewManagerWithDir(s.dir)
	if err != nil {
		return "", err
	}
	if current.LoadStatus() != fnd.StatusMissing {
		return "", fmt.Errorf("%s already holds a license; it was left as it is", stateFile(s.dir))
	}
	if usableErr := checkGrants(filepath.Dir(from)); usableErr != nil {
		return "", fmt.Errorf("the license in %s cannot be moved: %w", from, usableErr)
	}

	if copyErr := copyState(filepath.Dir(from), s.dir); copyErr != nil {
		return "", copyErr
	}
	if usableErr := checkGrants(s.dir); usableErr != nil {
		return "", errors.Join(
			fmt.Errorf("the copy in %s cannot be used: %w", s.dir, usableErr),
			os.Remove(stateFile(s.dir)),
		)
	}
	if removeErr := os.Remove(from); removeErr != nil {
		return "", fmt.Errorf("the license is now in %s, but the old file is still there: %w",
			stateFile(s.dir), removeErr)
	}
	return from, nil
}

// checkGrants refuses a directory whose license is not in force.
func checkGrants(dir string) error {
	m, err := NewManagerWithDir(dir)
	if err != nil {
		return err
	}
	switch {
	case m.IsActivated():
		return nil
	case m.LoadError() != nil:
		return m.LoadError()
	case m.GetState() == nil:
		return os.ErrNotExist
	default:
		return fmt.Errorf("it is not in force (%s)", InactiveReason(m))
	}
}

// copyState copies the license file between directories, resolved as the
// manager resolves its own: securedir refuses a link such as macOS's /etc.
func copyState(fromDir, toDir string) error {
	fromTrust, toTrust := paths.ServiceTrust(fromDir), paths.ServiceTrust(toDir)
	fromDir, err := securedir.Canonical(fromDir, fromTrust)
	if err != nil {
		return fmt.Errorf("open the license directory: %w", err)
	}
	toDir, err = securedir.Canonical(toDir, toTrust)
	if err != nil {
		return fmt.Errorf("open the license directory: %w", err)
	}
	f, err := securedir.OpenFile(stateFile(fromDir), os.O_RDONLY, fromTrust)
	if err != nil {
		return fmt.Errorf("open the license file: %w", err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(f)
	if err != nil {
		return fmt.Errorf("read the license file: %w", err)
	}
	if writeErr := securedir.WriteFile(stateFile(toDir), data, toTrust); writeErr != nil {
		return fmt.Errorf("write the license file: %w", writeErr)
	}
	return nil
}

// UnreadableStep is the fix for license state that cannot be read. The reason
// it is given names the path, and for a path roots securedir refuses, why:
// its owner, a link, or access beyond the trusted accounts.
func UnreadableStep(reason error) string {
	if hint := RejectedFor(reason).Hint(); hint != "" {
		return hint
	}
	if errors.Is(reason, securedir.ErrUntrustedOwner) || errors.Is(reason, securedir.ErrReparsePoint) ||
		errors.Is(reason, securedir.ErrUnsafeAccess) {
		return "seed keeps its license only where this account or root controls it: a regular file, " +
			"in directories they own, with no link on the way. Fix the path named above, " +
			"or run seed as the account that owns it."
	}
	return "restore this account's read access to the path named above."
}

// Owner is the account that owns a directory.
type Owner struct {
	UID  int
	Name string
}
