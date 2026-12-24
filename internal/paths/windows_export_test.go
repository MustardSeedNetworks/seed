//go:build windows

package paths

import "github.com/MustardSeedNetworks/roots/pkg/securedir"

// ExportInside exports inside for testing.
func ExportInside(root, dir string, own securedir.Options) bool { return inside(root, dir, own) }

// ExportSameFile exports sameFile for testing.
func ExportSameFile(a, b string) bool { return sameFile(a, b) }
