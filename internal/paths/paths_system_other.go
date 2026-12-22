//go:build !windows

package paths

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

// darwinRoot is where the macOS package installs the binary and the directory
// its launchd job works in, so the daemon's data and logs are there too.
const darwinRoot = "/usr/local/" + appName

// resolveSystemPaths sets system-level paths.
func resolveSystemPaths(p *Paths) { systemPathsFor(p, runtime.GOOS) }

// systemPathsFor sets the layout the installed service has on goos: the FHS
// directories, except that macOS keeps data and logs under darwinRoot.
func systemPathsFor(p *Paths, goos string) {
	p.ConfigDir = filepath.Join("/etc", appName)
	p.DataDir = filepath.Join("/var/lib", appName)
	p.LogDir = filepath.Join("/var/log", appName)
	p.CacheDir = filepath.Join("/var/cache", appName)
	p.BinaryDir = "/usr/local/bin"
	if goos == "darwin" {
		p.DataDir = darwinRoot
		p.LogDir = filepath.Join(darwinRoot, "logs")
		p.BinaryDir = darwinRoot
	}
}

// windowsSystemLayout is always false off Windows.
func windowsSystemLayout() bool { return false }

// systemConfigFile is the installed service's config, as resolveSystemPaths
// names it. /etc is root's, so only an install can have put it there.
const systemConfigFile = "/etc/" + appName + "/" + defaultConfig

// serviceInstalled reports whether this host has the service's config.
func serviceInstalled() bool { return configPresent(systemConfigFile) }

// configPresent reports whether path exists. A file this user may not read is
// still present: the caller then gets a permission error from the real config
// rather than an empty one of its own.
func configPresent(path string) bool {
	_, err := os.Stat(path)
	return err == nil || errors.Is(err, fs.ErrPermission)
}
