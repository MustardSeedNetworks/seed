// Package version provides build-time version information.
// The ldflags variables live here; roots' buildinfo resolves them and
// owns the /__version contract.
package version

import (
	"github.com/MustardSeedNetworks/roots/pkg/buildinfo"
	"github.com/MustardSeedNetworks/roots/pkg/fleet"
)

// These variables are set via ldflags at build time.
// Example: -ldflags "-X github.com/MustardSeedNetworks/seed/internal/version.Version=v1.0.0".
//
//nolint:gochecknoglobals // Build metadata injected via ldflags.
var (
	Version     string // Set via -ldflags
	Commit      string // Set via -ldflags
	BuildTime   string // Set via -ldflags
	UIBuildHash string // Set via -ldflags; md5 of all files under internal/api/ui
)

// Build is the running binary's build metadata: the ldflags values, with what
// they left empty filled from the Go toolchain.
func Build() buildinfo.Info {
	return buildinfo.Info{
		Product:     fleet.Seed,
		Version:     Version,
		Commit:      Commit,
		BuildTime:   BuildTime,
		UIBuildHash: UIBuildHash,
	}.Resolve()
}

// GetVersion returns the semantic version from build info.
func GetVersion() string { return Build().Version }

// GetCommit returns the git commit hash from build info.
func GetCommit() string { return Build().Commit }

// GetBuildTime returns the build timestamp from build info.
func GetBuildTime() string { return Build().BuildTime }

// GetReleaseTrain returns the calendar release train in YYYY.MM format.
func GetReleaseTrain() string { return buildinfo.ReleaseTrain(Build().BuildTime) }

// GetUIBuildHash returns the md5 hash of the embedded UI assets, or "unknown"
// when not injected via -ldflags at build time.
func GetUIBuildHash() string { return Build().UIBuildHash }

// BuildInfo is the running binary's build metadata, which /__version serves.
type BuildInfo struct {
	buildinfo.Info

	ReleaseTrain string `json:"releaseTrain"`
}

// Info returns all version information.
func Info() BuildInfo {
	b := Build()
	return BuildInfo{Info: b, ReleaseTrain: buildinfo.ReleaseTrain(b.BuildTime)}
}
