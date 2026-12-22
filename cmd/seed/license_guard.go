// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"fmt"

	"github.com/MustardSeedNetworks/seed/internal/license"
)

// serviceAccountRequiredError refuses a license change by any account but the
// one the host's service runs as (seed#4147). The state is in the service's own
// directory: a file root wrote there would be one the service cannot replace,
// and any other account cannot read what is there, let alone change it.
type serviceAccountRequiredError struct {
	dir     string
	owner   license.Owner
	command string
}

func (e *serviceAccountRequiredError) Error() string {
	sudo := "sudo"
	if e.owner.UID != 0 {
		sudo += " -u " + e.owner.Name
	}
	return fmt.Sprintf("the Seed service keeps its license in %s, and only its owner, %s, may change it. "+
		"Run this instead: %s seed license %s", e.dir, e.owner.Name, sudo, e.command)
}

// checkLicenseWriter refuses anyone but the owner writing service-owned license
// state. A service that runs as root (launchd on macOS) owns its directory as
// root, so root is its service account there; Windows is gated by elevation
// instead.
func checkLicenseWriter(euid int, serviceDir string, owner license.Owner, command string) error {
	if euid == owner.UID {
		return nil
	}
	return &serviceAccountRequiredError{dir: serviceDir, owner: owner, command: command}
}
