// SPDX-License-Identifier: BUSL-1.1

//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/user"
	"strconv"
	"syscall"

	"github.com/MustardSeedNetworks/seed/internal/paths"
)

// refuseRootLicenseWrite applies checkLicenseWriter to this process and the
// installed service's license directory. A host with no service install keeps
// the caller's own directory, which is the caller's to write.
func refuseRootLicenseWrite(command string) error {
	dir, ok := paths.ServiceConfigDir()
	if !ok {
		return nil
	}
	info, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("read the service's license directory: %w", err)
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("read the owner of %s", dir)
	}
	owner := dirOwner{uid: int(st.Uid), name: strconv.FormatUint(uint64(st.Uid), 10)}
	if u, lookupErr := user.LookupId(owner.name); lookupErr == nil {
		owner.name = u.Username
	}
	return checkLicenseWriter(os.Geteuid(), dir, owner, command)
}
