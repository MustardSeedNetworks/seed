// SPDX-License-Identifier: BUSL-1.1

//go:build !windows

package license

import (
	"fmt"
	"os"
	"os/user"
	"strconv"
	"syscall"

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

// serviceAccountHome is the service account's home directory, or empty on a
// host without the account.
func serviceAccountHome() string {
	u, err := user.Lookup(serviceAccount)
	if err != nil {
		return ""
	}
	return u.HomeDir
}

// DirOwner is the account that owns dir, by number when it has no name.
func DirOwner(dir string) (Owner, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return Owner{}, fmt.Errorf("read the license directory: %w", err)
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return Owner{}, fmt.Errorf("read the owner of %s", dir)
	}
	owner := Owner{UID: int(st.Uid), Name: strconv.FormatUint(uint64(st.Uid), 10)}
	if u, lookupErr := user.LookupId(owner.Name); lookupErr == nil {
		owner.Name = u.Username
	}
	return owner, nil
}
