package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

// environment sets all four variables until the test ends, or takes them away.
func environment(t *testing.T, set bool) {
	t.Helper()
	for name, value := range map[string]string{
		"SEED_HTTPS_PORT": "9443", "SEED_PUBLIC_ORIGIN": "https://env.example.com",
		"SEED_TLS_CERT_FILE": "env.crt", "SEED_TLS_KEY_FILE": "env.key",
	} {
		t.Setenv(name, value)
		if !set {
			require.NoError(t, os.Unsetenv(name))
		}
	}
}

func load(t *testing.T, path string) *config.Config {
	t.Helper()
	cfg, err := config.Load(path)
	require.NoError(t, err)
	return cfg
}

func TestValuesFromTheEnvironmentAreNotSaved(t *testing.T) {
	fromEnvironment := config.ServerConfig{
		Port: 9443, PublicOrigin: "https://env.example.com", CertFile: "env.crt", KeyFile: "env.key",
	}
	own := config.ServerConfig{
		Port: 8080, PublicOrigin: "https://own.example.com", CertFile: "own.crt", KeyFile: "own.key",
	}
	for name, stored := range map[string]config.ServerConfig{
		"the first start": config.DefaultConfig().Server, "a file with its own": own,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "seed.json")
			environment(t, false)
			if stored == own {
				cfg := load(t, path)
				cfg.Server = own
				require.NoError(t, cfg.Save(path))
			}
			environment(t, true)
			cfg := load(t, path)
			require.Equal(t, fromEnvironment, cfg.Server)
			cfg.Logging.Level = "debug"
			require.NoError(t, cfg.Save(path))
			require.Equal(t, fromEnvironment, cfg.Server, "a save leaves the running ones alone")
			require.Equal(t, fromEnvironment, load(t, path).Server)

			environment(t, false)
			cfg = load(t, path)
			require.Equal(t, stored, cfg.Server)
			require.Equal(t, "debug", cfg.Logging.Level)
		})
	}
}

func TestWhatTheOperatorChangedIsSaved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "seed.json")
	environment(t, true)
	cfg := load(t, path)
	cfg.Server.PublicOrigin = "https://new.example.com"
	require.NoError(t, cfg.Save(path))
	environment(t, false)
	want := config.DefaultConfig().Server
	want.PublicOrigin = "https://new.example.com"
	require.Equal(t, want, load(t, path).Server)
}

// The Windows service makes the paths absolute and saves a document of its own.
func TestAnchoredPathsFromTheEnvironmentAreNotSaved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "seed.json")
	own := `{"version":2,"server":{"port":8443,"cert_file":"own.crt","key_file":"own.key"}}`
	require.NoError(t, os.WriteFile(path, []byte(own), 0o600))
	environment(t, true)
	cfg := load(t, path)
	cfg.AnchorServerFiles(func(p string) string { return "/data/" + p })
	require.Equal(t, "/data/env.crt", cfg.Server.CertFile)
	data, err := cfg.Marshal()
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, data, 0o600))
	environment(t, false)
	want := config.ServerConfig{Port: 8443, CertFile: "/data/own.crt", KeyFile: "/data/own.key"}
	require.Equal(t, want, load(t, path).Server)
}

// A restored backup is loaded with the same environment.
func TestARestoredCopyDoesNotSaveTheEnvironment(t *testing.T) {
	path := filepath.Join(t.TempDir(), "seed.json")
	environment(t, true)
	running := config.DefaultConfig()
	running.CopyFieldsFrom(load(t, path))
	require.Equal(t, 9443, running.Server.Port)
	require.NoError(t, running.Save(path))
	environment(t, false)
	require.Equal(t, config.DefaultConfig().Server, load(t, path).Server)
}
