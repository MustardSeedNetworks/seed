//go:build darwin

package detection

import (
	"slices"

	"github.com/MustardSeedNetworks/roots/pkg/corewlan"
)

// typeByPlatform knows the host's Wi-Fi adapters.
//
// CoreWLAN answers this without Location Services authorization — the interface
// list is not a network identifier — so it is the one reliable signal on a Mac,
// where the Wi-Fi adapter is `en0` and every name pattern reads that as
// Ethernet (#2670).
func typeByPlatform(name string) string {
	names, err := corewlan.Interfaces()
	if err != nil || !slices.Contains(names, name) {
		return ""
	}
	return TypeWifi
}
