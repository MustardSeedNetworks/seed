//go:build !windows

package paths

// ExportConfigPresent exports configPresent for testing.
func ExportConfigPresent(path string) bool { return configPresent(path) }

// ExportSystemPathsFor resolves the system layout goos has.
func ExportSystemPathsFor(goos string) *Paths {
	p := &Paths{Mode: ModeSystem}
	systemPathsFor(p, goos)
	return p
}

// SystemConfigFile is the config whose presence selects the system layout.
const SystemConfigFile = systemConfigFile
