// SPDX-License-Identifier: BUSL-1.1

package main

// refuseRootLicenseWrite has nothing to refuse on Windows: the service's
// directory is SYSTEM's and Administrators', and requireElevation already
// demands an elevated shell for it.
func refuseRootLicenseWrite(string) error { return nil }
