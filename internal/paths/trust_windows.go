// SPDX-License-Identifier: BUSL-1.1

package paths

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/winservice"
)

// ServiceTrust is the trust for what is kept in dir. The service trusts SYSTEM and
// Administrators alone and refuses to start on anything else in its tree, so what
// an administrator's console writes there must not add its own account. Anywhere
// else the account running the process is trusted: securedir's Windows trust set
// has no implicit effective user, and would refuse a directory that account owns.
func ServiceTrust(dir string) securedir.Options {
	own, err := ownTrust()
	if err != nil {
		return securedir.Options{}
	}
	// When it cannot tell, dir counts as inside. A user whose own directory that is
	// gets refused at once; the other mistake would keep the service from starting.
	if in, insideErr := inside(Resolve(ModeSystem).Root, dir, own); in || insideErr != nil {
		return securedir.Options{}
	}
	return own
}

func ownTrust() (securedir.Options, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return securedir.Options{}, fmt.Errorf("read this process's account: %w", err)
	}
	return securedir.Options{ExtraTrustedSIDs: []string{user.User.Sid.String()}}, nil
}

// InstallTrust is ServiceTrust for dir, a directory of the install that configPath
// configures. The service may keep its data outside its tree, and trusts the
// console's account no more there.
func InstallTrust(configPath, dir string) securedir.Options {
	if isServiceConfig(configPath) {
		return securedir.Options{}
	}
	return ServiceTrust(dir)
}

// isServiceConfig reports whether the installed service reads its configuration from
// path, or would once it is installed. When it cannot tell, it does.
func isServiceConfig(path string) bool {
	env, err := winservice.InstalledEnvironment(WindowsServiceName)
	if err != nil && !securedir.OutOfSight(err) {
		return true
	}
	service := winservice.Setting(env, "SEED_CONFIG_PATH")
	if service == "" {
		service = Resolve(ModeSystem).ConfigFile
	}
	return MayBeSameFile(path, service)
}

// ProcessTrust is the trust for what the process running over dir keeps there,
// which on Windows is ServiceTrust: seed serve may be started by hand over the
// service's tree.
func ProcessTrust(dir string) securedir.Options { return ServiceTrust(dir) }

// inside reports whether dir is root or below it, whatever way it is written: a
// short name, a \\?\ prefix or a junction names the same tree. A dir that is not
// there yet is judged by its nearest parent that is. An error means that it cannot
// tell.
func inside(root, dir string, own securedir.Options) (bool, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return false, err
	}
	tree, err := os.Stat(root)
	if errors.Is(err, fs.ErrNotExist) || securedir.OutOfSight(err) {
		return isUnder(root, dir), nil
	}
	if err != nil {
		return false, err
	}
	// Resolved first: a junction to a folder that is not there yet looks missing
	// itself, and what is created through it lands in its target.
	if dir, err = securedir.Canonical(dir, own); err != nil {
		return false, err
	}
	for {
		info, statErr := os.Stat(dir)
		if statErr != nil && !errors.Is(statErr, fs.ErrNotExist) {
			return false, statErr
		}
		if statErr == nil && os.SameFile(tree, info) {
			return true, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false, nil
		}
		dir = parent
	}
}

// isUnder is inside for a root that is not there or out of sight, as Windows compares names. It
// does not see through a short name or a junction: there is no tree to compare with.
func isUnder(root, dir string) bool {
	root, dir = strings.ToLower(filepath.Clean(root)), strings.ToLower(filepath.Clean(dir))
	return dir == root || strings.HasPrefix(dir, root+string(filepath.Separator))
}

// ServiceAccountHome is empty: the Windows service runs as LocalSystem, whose
// profile is the process's own home.
func ServiceAccountHome() string { return "" }
