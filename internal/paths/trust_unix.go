// SPDX-License-Identifier: BUSL-1.1

//go:build !windows

package paths

import (
	"os"
	"os/user"
	"strconv"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"
)

// serviceAccount is the account the Linux packages run the service as
// (deploy/deb/seed.service). Root reads and writes state that account owns
// (seed#4147), so it is trusted beside the process's own account.
const serviceAccount = "seed"

// ServiceTrust trusts the service account beside the process's own account
// (which securedir trusts implicitly on unix), looked up by name: a UID taken from
// the directory's owner would trust whoever owns it. A host without the account
// (macOS, where launchd runs the service as root, or no service install)
// trusts the process's account and root alone.
func ServiceTrust(string) securedir.Options {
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

// InstallTrust is ServiceTrust: the service's account is trusted wherever the data
// is, whichever configuration names it.
func InstallTrust(_, dir string) securedir.Options { return ServiceTrust(dir) }

// ProcessTrust is the trust for what the process running over dir keeps there:
// securedir trusts its account and root implicitly on unix, and nobody else is.
func ProcessTrust(string) securedir.Options { return securedir.Options{} }

// CreateArchive creates path as [securedir.CreateFile] does: mode 0600, which the
// service accepts in its own directories too.
func CreateArchive(path string) (*os.File, error) { return securedir.CreateFile(path) }

// ServiceAccountHome is the service account's home directory, or empty on a
// host without the account.
func ServiceAccountHome() string {
	u, err := user.Lookup(serviceAccount)
	if err != nil {
		return ""
	}
	return u.HomeDir
}
