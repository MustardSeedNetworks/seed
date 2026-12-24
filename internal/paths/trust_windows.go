// SPDX-License-Identifier: BUSL-1.1

package paths

import (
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
	if inside(Resolve(ModeSystem).Root, dir) {
		return securedir.Options{}
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return securedir.Options{}
	}
	return securedir.Options{ExtraTrustedSIDs: []string{user.User.Sid.String()}}
}

// inside reports whether dir is root or below it, as Windows compares names.
func inside(root, dir string) bool {
	root, dir = strings.ToLower(filepath.Clean(root)), strings.ToLower(filepath.Clean(dir))
	return dir == root || strings.HasPrefix(dir, root+string(filepath.Separator))
}

// ServiceAccountHome is empty: the Windows service runs as LocalSystem, whose
// profile is the process's own home.
func ServiceAccountHome() string { return "" }
