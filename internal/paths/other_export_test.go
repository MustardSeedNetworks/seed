//go:build !windows

package paths

// ExportConfigPresent exports configPresent for testing.
func ExportConfigPresent(path string) bool { return configPresent(path) }

// SystemConfigFile is the config whose presence selects the system layout.
const SystemConfigFile = systemConfigFile
