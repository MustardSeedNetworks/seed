package management

import "github.com/MustardSeedNetworks/seed/internal/config"

// CableTest returns the current cable-test settings.
func (s *Service) CableTest() config.CableTestConfig {
	var out config.CableTestConfig
	s.store.Read(func(cfg *config.Config) { out = cfg.CableTest })
	return out
}

// UpdateCableTest persists the cable-test settings.
func (s *Service) UpdateCableTest(in config.CableTestConfig) error {
	return s.store.Write(func(cfg *config.Config) error {
		cfg.CableTest = in
		return nil
	})
}
