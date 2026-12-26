// SPDX-License-Identifier: BUSL-1.1

package ifapproval

import (
	"fmt"
	"regexp"
)

// maxLinuxName is the kernel's limit.
const maxLinuxName = 15

// On Linux both root helpers put the name into files, units and commands, so it
// is less than the kernel would allow.
var linuxName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*(?:\.[A-Za-z0-9_-]+)*$`)

// CheckLinuxName answers why an interface on Linux cannot be approved or
// changed under its name.
func CheckLinuxName(name string) error {
	if len(name) > maxLinuxName || !linuxName.MatchString(name) {
		return fmt.Errorf("%q is not an interface name that Seed uses: up to %d letters, digits, _ and -, "+
			"with a letter, digit or _ first, and single dots between them", name, maxLinuxName)
	}
	return nil
}
