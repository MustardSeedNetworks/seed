// SPDX-License-Identifier: BUSL-1.1

package main

// refuseForeignLicenseWrite has nothing to refuse on Windows: the service's
// directory is SYSTEM's and Administrators', and requireElevation already
// demands an elevated shell for it.
func refuseForeignLicenseWrite(string) error { return nil }
