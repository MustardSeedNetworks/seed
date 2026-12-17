package auth

import "github.com/MustardSeedNetworks/foundation/pkg/passwordpolicy"

// ExportBreachChecker exposes breachChecker for testing.
func ExportBreachChecker() passwordpolicy.BreachChecker {
	return breachChecker()
}

// ExportExtractTokenFromSubprotocol exports extractTokenFromSubprotocol for testing.
func ExportExtractTokenFromSubprotocol(protocols string) string {
	return extractTokenFromSubprotocol(protocols)
}

// ManagerUsername returns the username from a Manager for testing.
func (m *Manager) ManagerUsername() string {
	return m.username
}
