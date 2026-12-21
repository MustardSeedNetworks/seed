// SPDX-License-Identifier: BUSL-1.1

package license

import "github.com/MustardSeedNetworks/roots/pkg/securedir"

// serviceTrust is empty on Windows: the service runs as LocalSystem, which
// securedir already trusts, and its directories are prepared with the same
// options (cmd/seed/cmd_service_windows.go).
func serviceTrust() securedir.Options {
	return securedir.Options{}
}
