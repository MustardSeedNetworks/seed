package auth

import "github.com/MustardSeedNetworks/roots/pkg/passwordpolicy"

// ExportBreachChecker exposes the breach checker policyContext builds.
func ExportBreachChecker(setupComplete func() (bool, error)) (passwordpolicy.BreachChecker, error) {
	policy, err := policyContext(nil, setupComplete)
	return policy.Breach, err
}

// ExportExtractTokenFromSubprotocol exports extractTokenFromSubprotocol for testing.
func ExportExtractTokenFromSubprotocol(protocols string) string {
	return extractTokenFromSubprotocol(protocols)
}

// ManagerUsername returns the username from a Manager for testing.
func (m *Manager) ManagerUsername() string {
	return m.username
}
