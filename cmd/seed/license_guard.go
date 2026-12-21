// SPDX-License-Identifier: BUSL-1.1

package main

import "fmt"

// serviceAccountRequiredError refuses a license change by root on a host whose
// service runs as another account (seed#4147). The state is in the service's
// own directory; root may read it, but a file root wrote there would be one the
// service cannot replace, so the change has to be made as the service account.
type serviceAccountRequiredError struct {
	dir     string
	account string
	command string
}

func (e *serviceAccountRequiredError) Error() string {
	return fmt.Sprintf("the Seed service keeps its license in %s, which %s owns; root only reads it. "+
		"Run this as the service account instead: sudo -u %s seed license %s",
		e.dir, e.account, e.account, e.command)
}

// dirOwner is the account that owns a directory.
type dirOwner struct {
	uid  int
	name string
}

// checkLicenseWriter refuses root writing service-owned license state. A
// service that runs as root (launchd on macOS) owns its directory as root, so
// root is its service account there; Windows is gated by elevation instead.
func checkLicenseWriter(euid int, serviceDir string, owner dirOwner, command string) error {
	if euid != 0 || owner.uid == 0 {
		return nil
	}
	return &serviceAccountRequiredError{dir: serviceDir, account: owner.name, command: command}
}
