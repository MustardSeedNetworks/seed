// SPDX-License-Identifier: BUSL-1.1

//go:build !windows

package license

import (
	"os/user"
	"strconv"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"
)

// serviceAccount is the account the Linux packages run the service as
// (deploy/deb/seed.service). Root reads the license state that account owns
// (seed#4147), so it is trusted beside the process's own account.
const serviceAccount = "seed"

// licenseTrust trusts the service account beside the process's own account
// (which securedir trusts implicitly on unix), looked up by name: a UID taken from
// the directory's owner would trust whoever owns it. A host without the account
// (macOS, where launchd runs the service as root, or no service install)
// trusts the process's account and root alone.
func licenseTrust() securedir.Options {
	u, err := user.Lookup(serviceAccount)
	if err != nil {
		return securedir.Options{}
	}
	uid, err := strconv.Atoi(u.Uid)
	if err != nil {
		return securedir.Options{}
	}
	return securedir.Options{ExtraTrustedUIDs: []int{uid}}
}
