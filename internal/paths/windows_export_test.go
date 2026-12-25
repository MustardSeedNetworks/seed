//go:build windows

package paths

import "github.com/MustardSeedNetworks/roots/pkg/securedir"

// ExportInside is inside as ServiceTrust takes it, for testing.
func ExportInside(root, dir string, own securedir.Options) bool {
	in, err := inside(root, dir, own)
	return in || err != nil
}

// ExportSameFile exports sameFile for testing.
func ExportSameFile(a, b string) bool { return sameFile(a, b) }
