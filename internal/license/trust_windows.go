// SPDX-License-Identifier: BUSL-1.1

package license

import (
	"errors"

	"golang.org/x/sys/windows"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"
)

// licenseTrust trusts the account running the process: securedir's Windows
// trust set has no implicit effective user, so a directory that account owns
// would otherwise be refused. The service runs as LocalSystem, which securedir
// already trusts, as it does Administrators for an elevated `seed license`.
func licenseTrust() securedir.Options {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return securedir.Options{}
	}
	return securedir.Options{ExtraTrustedSIDs: []string{user.User.Sid.String()}}
}

// serviceAccountHome is empty: the Windows service runs as LocalSystem, whose
// profile is the process's own home.
func serviceAccountHome() string { return "" }

// DirOwner is not needed on Windows, where an elevated console writes the
// service's directory.
func DirOwner(string) (Owner, error) { return Owner{}, errors.ErrUnsupported }
