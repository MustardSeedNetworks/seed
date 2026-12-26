//go:build !darwin && !windows

package detection

// typeByPlatform leaves the type to the name, which Linux derives from it.
func typeByPlatform(string) string { return "" }
