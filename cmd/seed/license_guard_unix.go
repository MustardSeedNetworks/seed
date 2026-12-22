// SPDX-License-Identifier: BUSL-1.1

//go:build !windows

package main

import (
	"os"

	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/paths"
)

// refuseForeignLicenseWrite applies checkLicenseWriter to this process and the
// installed service's license directory. A host with no service install keeps
// the caller's own directory, which is the caller's to write.
func refuseForeignLicenseWrite(command string) error {
	dir, ok := paths.ServiceConfigDir()
	if !ok {
		return nil
	}
	owner, err := license.DirOwner(dir)
	if err != nil {
		return err
	}
	return checkLicenseWriter(os.Geteuid(), dir, owner, command)
}
