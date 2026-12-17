package auth

import "os"

// SetHIBPEndpointForTest swaps the HIBP endpoint URL (used to point at
// a [httptest.Server]) via the SEED_HIBP_ENDPOINT_TEST environment
// variable. Returns a restore function the test should defer.
//
// We use the env-var seam rather than a package-level mutable variable
// so that the production code path keeps no global state (satisfying
// gochecknoglobals) while still letting tests redirect requests.
func SetHIBPEndpointForTest(url string) func() {
	orig, hadOrig := os.LookupEnv(hibpEnvEndpoint)
	_ = os.Setenv(hibpEnvEndpoint, url)
	return func() {
		if hadOrig {
			_ = os.Setenv(hibpEnvEndpoint, orig)
			return
		}
		_ = os.Unsetenv(hibpEnvEndpoint)
	}
}

// ExportExtractTokenFromSubprotocol exports extractTokenFromSubprotocol for testing.
func ExportExtractTokenFromSubprotocol(protocols string) string {
	return extractTokenFromSubprotocol(protocols)
}

// ManagerUsername returns the username from a Manager for testing.
func (m *Manager) ManagerUsername() string {
	return m.username
}
