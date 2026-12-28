package iperf

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/MustardSeedNetworks/seed/internal/logging"

	"github.com/MustardSeedNetworks/seed/internal/platform/procrun"
)

// findIperf3Binary returns the path of the resolved iperf3 binary.
func findIperf3Binary() (string, error) {
	b, err := resolveIperf3()
	return b.path, err
}

// resolveIperf3 locates the iperf3 binary, probing each candidate once and
// caching the first that answers: the one that came with Seed, then the one in PATH.
func resolveIperf3() (iperfBinary, error) {
	if cached := getIperfBinary(); cached.path != "" {
		return cached, nil
	}

	var searchedPaths []string
	if program, err := os.Executable(); err == nil {
		// On macOS the seed command is a link into Seed's folder.
		if resolved, linkErr := filepath.EvalSymlinks(program); linkErr == nil {
			program = resolved
		}
		path := OwnPath(program)
		searchedPaths = []string{path}
		if info, statErr := os.Stat(path); statErr == nil && info.Mode()&0o111 != 0 {
			if version, ok := probeVersion(path); ok {
				b := iperfBinary{path: path, version: version}
				setIperfBinary(b)
				logging.GetLogger().Info("Using the iperf3 that came with Seed", "path", path)
				return b, nil
			}
			logging.GetLogger().Warn("The iperf3 that came with Seed does not start", "path", path)
		}
	}

	path, systemErr := findSystemIperf3()
	if systemErr == nil {
		if version, ok := probeVersion(path); ok {
			b := iperfBinary{path: path, version: version}
			setIperfBinary(b)
			logging.GetLogger().Info("Using system iperf3 binary", "path", path)
			return b, nil
		}
		logging.GetLogger().Warn("System iperf3 binary failed validation", "path", path)
	}

	// Not found - return detailed error with install instructions.
	return iperfBinary{}, &NotFoundError{
		SearchedPaths: searchedPaths,
		SystemError:   systemErr,
	}
}

// OwnPath returns the one place where the iperf3 that came with the Seed at program lies:
// beside it in an unpacked archive and on macOS, and at [LibPath] for a Seed in a bin
// folder, because an iperf3 in there is the distribution's.
func OwnPath(program string) string {
	if folder := filepath.Dir(program); filepath.Base(folder) != "bin" {
		return filepath.Join(folder, "iperf3")
	}
	return LibPath(program)
}

// LibPath returns where the .deb, the .rpm and `seed install` put the iperf3 for the Seed
// at program: /usr/lib/seed/iperf3 for /usr/bin/seed. No bin folder gets a second iperf3.
func LibPath(program string) string {
	return filepath.Join(filepath.Dir(filepath.Dir(program)), "lib", "seed", "iperf3")
}

// probeVersion runs the binary's --version and reports whether it answered as
// iperf3, with the version it named.
func probeVersion(path string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), versionCheckTimeout)
	defer cancel()

	out, err := procrun.Output(exec.CommandContext(ctx, path, "--version"))
	if err != nil || !strings.Contains(string(out), "iperf") {
		return "", false
	}

	return parseVersion(string(out)), true
}

// parseVersion extracts the version from --version output such as
// "iperf 3.16 (cJSON 1.7.17)\n...", returning "v3.16".
func parseVersion(out string) string {
	line, _, _ := strings.Cut(out, "\n")
	line = strings.TrimSpace(line)
	if parts := strings.Fields(line); len(parts) >= minVersionParts {
		return "v" + parts[1]
	}
	return line
}

// CheckInstalled checks if iperf3 is available.
func CheckInstalled() error {
	_, err := resolveIperf3()
	return err
}

// GetVersion returns the installed iperf3 version, read once when the binary
// was resolved.
func GetVersion() (string, error) {
	b, err := resolveIperf3()
	if err != nil {
		return "", err
	}
	return b.version, nil
}

// ValidateVersion checks if the installed iperf3 version meets minimum requirements.
func ValidateVersion() error {
	version, err := GetVersion()
	if err != nil {
		return fmt.Errorf("failed to get version: %w", err)
	}

	// Remove 'v' prefix for comparison
	version = strings.TrimPrefix(version, "v")

	// Compare version strings (simple lexicographic comparison works for x.y format)
	if compareVersions(version, minSupportedVersion) < 0 {
		return fmt.Errorf(
			"iperf3 version %s is below minimum supported version %s",
			version,
			minSupportedVersion,
		)
	}

	return nil
}

// compareVersions compares two version strings in format "x.y" or "x.y.z"
// Returns: -1 if v1 < v2, 0 if v1 == v2, 1 if v1 > v2.
func compareVersions(v1, v2 string) int {
	parts1 := strings.Split(v1, ".")
	parts2 := strings.Split(v2, ".")

	// Compare each part
	for i := 0; i < len(parts1) || i < len(parts2); i++ {
		var n1, n2 int

		if i < len(parts1) {
			_, _ = fmt.Sscanf(parts1[i], "%d", &n1)
		}
		if i < len(parts2) {
			_, _ = fmt.Sscanf(parts2[i], "%d", &n2)
		}

		if n1 < n2 {
			return -1
		}
		if n1 > n2 {
			return 1
		}
	}

	return 0
}
