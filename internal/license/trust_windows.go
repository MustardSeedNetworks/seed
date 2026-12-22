// SPDX-License-Identifier: BUSL-1.1

package license

import (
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
