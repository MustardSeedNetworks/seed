package iperf_test

import (
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/iperf"
)

// TestGetInstallInstructionsContentValidation tests install instructions content validation.
func TestGetInstallInstructionsContentValidation(t *testing.T) {
	t.Parallel()

	instructions := iperf.GetInstallInstructions()

	// Must always contain these
	required := []string{
		"iperf3",
		"not installed",
		"esnet/iperf",
	}

	for _, req := range required {
		if !strings.Contains(instructions, req) {
			t.Errorf("Instructions should contain %q", req)
		}
	}

	// Should contain source build instructions
	if !strings.Contains(instructions, "configure") && !strings.Contains(instructions, "make") {
		t.Error("Instructions should contain build commands")
	}
}

// TestFindSystemIperf3Error tests FindSystemIperf3 error handling.
func TestFindSystemIperf3Error(t *testing.T) {
	// Note: Cannot use t.Parallel() with t.Setenv()

	// Temporarily clear PATH to force error
	t.Setenv("PATH", "")

	_, err := iperf.FindSystemIperf3()
	if err == nil {
		t.Error("Expected error with empty PATH")
	}
	// PATH is automatically restored by t.Setenv()
}

// TestValidateBinaryEdgeCases tests binary validation edge cases.
func TestValidateBinaryEdgeCases(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		path     string
		expected bool
	}{
		{"empty path", "", false},
		{"space only", "   ", false},
		{"non-existent", "/definitely/not/a/real/path/iperf3", false},
		{"root path", "/", false},
		{"dot path", ".", false},
		{"double dot", "..", false},
		{"null bytes", "iperf3\x00malicious", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			result := iperf.ValidateBinary(tt.path)
			if result != tt.expected {
				t.Errorf("ValidateBinary(%q) = %v, want %v", tt.path, result, tt.expected)
			}
		})
	}
}

// TestGetBesidePathsUniqueness tests that beside paths are unique.
func TestGetBesidePathsUniqueness(t *testing.T) {
	t.Parallel()

	paths := iperf.GetBesidePaths()

	// Check for duplicates
	seen := make(map[string]bool)
	for _, path := range paths {
		if seen[path] {
			t.Errorf("Duplicate path found: %s", path)
		}
		seen[path] = true
	}
}

// TestBinaryPathCachingThreadSafety tests thread-safe caching.
func TestBinaryPathCachingThreadSafety(t *testing.T) {
	t.Parallel()

	iperf.KeepIperfBinary(t)

	done := make(chan bool)
	numGoroutines := 20
	iterations := 100

	// Concurrent reads and writes
	for i := range numGoroutines {
		go func(id int) {
			for j := range iterations {
				if j%2 == 0 {
					iperf.SetIperfBinaryPath("/test/path/" + string(rune('a'+id)))
				} else {
					_ = iperf.IperfBinaryPath()
				}
			}
			done <- true
		}(i)
	}

	// Wait for all goroutines
	for range numGoroutines {
		<-done
	}
}

// TestClearIperfBinaryPath tests clearing the cached path.
func TestClearIperfBinaryPath(t *testing.T) {
	iperf.KeepIperfBinary(t)

	// Set a value
	iperf.SetIperfBinaryPath("/test/path/iperf3")
	if iperf.IperfBinaryPath() != "/test/path/iperf3" {
		t.Error("Path should be set")
	}

	// Clear it
	iperf.ClearIperfBinaryPath()
	if iperf.IperfBinaryPath() != "" {
		t.Errorf("Path should be empty after clear, got %q", iperf.IperfBinaryPath())
	}
}

// TestFindIperf3BinaryWithPresetPath tests finding with preset cached path.
func TestFindIperf3BinaryWithPresetPath(t *testing.T) {
	iperf.KeepIperfBinary(t)

	// Set a cached path
	cachedPath := "/cached/iperf3/path"
	iperf.SetIperfBinaryPath(cachedPath)

	// FindIperf3Binary should return cached path
	path, err := iperf.FindIperf3Binary()
	if err != nil {
		t.Errorf("Unexpected error with cached path: %v", err)
	}
	if path != cachedPath {
		t.Errorf("Path = %q, want %q", path, cachedPath)
	}
}

// TestMinSupportedVersionExported tests the exported MinSupportedVersion constant.
func TestMinSupportedVersionExported(t *testing.T) {
	t.Parallel()

	version := iperf.MinSupportedVersion

	if version == "" {
		t.Fatal("MinSupportedVersion should not be empty")
	}

	// Should be a valid version
	parts := strings.Split(version, ".")
	if len(parts) < 2 {
		t.Errorf("MinSupportedVersion should have major.minor format: %s", version)
	}
}

// TestVersionCheckTimeoutExported tests exported timeout constant.
func TestVersionCheckTimeoutExported(t *testing.T) {
	t.Parallel()

	if iperf.VersionCheckTimeout <= 0 {
		t.Error("VersionCheckTimeout should be positive")
	}
}
