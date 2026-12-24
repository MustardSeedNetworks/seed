// SPDX-License-Identifier: BUSL-1.1

package paths

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"
)

// ServiceTrust is the trust for what is kept in dir. The service trusts SYSTEM and
// Administrators alone and refuses to start on anything else in its tree, so what
// an administrator's console writes there must not add its own account. Anywhere
// else the account running the process is trusted: securedir's Windows trust set
// has no implicit effective user, and would refuse a directory that account owns.
func ServiceTrust(dir string) securedir.Options {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return securedir.Options{}
	}
	own := securedir.Options{ExtraTrustedSIDs: []string{user.User.Sid.String()}}
	if inside(Resolve(ModeSystem).Root, dir, own) {
		return securedir.Options{}
	}
	return own
}

// inside reports whether dir is root or below it, whatever way it is written: a
// short name, a \\?\ prefix or a junction names the same tree. A dir that is not
// there yet is judged by its nearest parent that is.
func inside(root, dir string, own securedir.Options) bool {
	tree, err := os.Stat(root)
	if err != nil {
		return isUnder(root, dir)
	}
	if resolved, resolveErr := securedir.Canonical(dir, own); resolveErr == nil {
		dir = resolved
	}
	for at := filepath.Clean(dir); ; at = filepath.Dir(at) {
		if info, statErr := os.Stat(at); statErr == nil && os.SameFile(tree, info) {
			return true
		}
		if at == filepath.Dir(at) {
			return false
		}
	}
}

// isUnder is inside for a root that is not there, as Windows compares names.
func isUnder(root, dir string) bool {
	root, dir = strings.ToLower(filepath.Clean(root)), strings.ToLower(filepath.Clean(dir))
	return dir == root || strings.HasPrefix(dir, root+string(filepath.Separator))
}

// ServiceAccountHome is empty: the Windows service runs as LocalSystem, whose
// profile is the process's own home.
func ServiceAccountHome() string { return "" }
