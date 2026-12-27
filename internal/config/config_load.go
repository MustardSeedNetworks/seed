package config

// config_load.go contains the JSON Load/Save lifecycle: file reads, migration
// orchestration, backup-on-save, and first-boot credential bootstrap.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"

	"github.com/MustardSeedNetworks/roots/pkg/atomicfile"
	"github.com/MustardSeedNetworks/roots/pkg/runas"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// configFileMode is the permission the config is written with: owner-only,
// because it carries credentials.
const configFileMode = 0o600

// maxCommandConfig is more than any config the daemon writes.
const maxCommandConfig = 16 << 20

// LoadForCommand is [Load] for a command, which root may run before it can know
// whose install it works on. It reads the config with [ReadForCommand].
func LoadForCommand(path string) (*Config, error) {
	return load(path, func(name string) ([]byte, error) { return ReadForCommand(name, maxCommandConfig) })
}

// ReadForCommand reads a file of the install, of up to limit bytes, with
// [runas.ReadFile]. On Windows that refuses every link in the path, but the service
// starts behind one that only administrators or the system control: that is how the
// data is kept on another disk. Such a link is followed here too, until Seed takes
// the version of roots whose ReadFile does it (plan row D-SEED-403).
func ReadForCommand(path string, limit int64) ([]byte, error) {
	data, err := runas.ReadFile(path, limit)
	if runtime.GOOS != "windows" || !errors.Is(err, runas.ErrNotServiceFile) {
		return data, err
	}
	target, linkErr := filepath.Abs(path)
	if linkErr == nil {
		target, linkErr = securedir.Canonical(target, securedir.Options{})
	}
	if linkErr != nil {
		return nil, errors.Join(err, linkErr)
	}
	return runas.ReadFile(target, limit)
}

// Load reads configuration from a JSON file.
// An older format is converted. A file without a number is refused, and so is one of a
// later format, unless that names this one in readable_from.
func Load(path string) (*Config, error) { return load(path, os.ReadFile) }

func load(path string, read func(string) ([]byte, error)) (*Config, error) {
	if err := rejectRemovedTLSEnvironment(); err != nil {
		return nil, err
	}
	cfg := DefaultConfig()

	data, readErr := read(path)
	if readErr != nil {
		if !errors.Is(readErr, fs.ErrNotExist) {
			return nil, fmt.Errorf("read config file: %w", readErr)
		}
	} else if dropped, decodeErr := decode(data, cfg); decodeErr == nil {
		sayDropped(dropped)
	} else if Unusable(decodeErr) {
		return nil, fmt.Errorf("%s: %w. %s", path, decodeErr, advice(decodeErr))
	} else {
		return nil, decodeErr
	}

	if envErr := applyConfigServerEnv(cfg); envErr != nil {
		return nil, envErr
	}

	return cfg, nil
}

// decodeAndMigrate brings the document forward to the current schema version
// and decodes it.
//
// Deliberately in memory only. Writing back would give Load a side effect on
// the file it was asked to read, and it is not needed: the migration is
// idempotent and costs a map walk, and the first Save after this writes the
// new spelling anyway. So an install that never changes a setting keeps its
// file as the operator left it, and one that does self-heals.
func decodeAndMigrate(data []byte, cfg *Config) ([]removedKey, error) {
	migrated, stripped, _, err := migrateJSON(data)
	if err != nil {
		return nil, err
	}
	if unmarshalErr := json.Unmarshal(migrated, cfg); unmarshalErr != nil {
		return nil, fmt.Errorf("parse config JSON: %w", unmarshalErr)
	}
	return stripped, nil
}

// sayDropped logs one line per key, naming where the setting went. Without this the
// operator would find the setting quietly absent after an upgrade.
func sayDropped(keys []removedKey) {
	for _, removed := range keys {
		logging.GetLogger().Warn("Dropped a setting this version no longer has",
			"key", removed.String(),
			"replacement", removed.replacement)
	}
}

// RemoveOldSettings takes the settings this version no longer has out of the file
// at path, which c was loaded from, and reports whether it held any. Everything
// else in it stays as it was. Only the running service calls it: [Load] never
// writes.
func (c *Config) RemoveOldSettings(path string) (bool, error) {
	c.saving.Lock()
	defer c.saving.Unlock()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("read config file: %w", err)
	}
	if err = checkNumber(data); err != nil {
		return false, err
	}
	if numberOf(data) > ConfigVersion {
		return false, nil // its settings are the later version's to remove
	}
	cleaned, _, changed, err := migrateJSON(data)
	if err != nil || !changed {
		return false, err
	}
	if err = writeFile(path, cleaned); err != nil {
		return false, fmt.Errorf("write config file: %w", err)
	}
	return true, nil
}

// writeFile replaces the settings file at path, never truncating it: a crash or a
// full disk midway leaves the previous one intact, and a concurrent reader never
// sees a partial file (seed#2747).
func writeFile(path string, data []byte) error {
	return atomicfile.WriteFile(path, data, configFileMode)
}

// LoadPlaces reads only where the config at path keeps an install's files, for a
// command that has to work although [Load] refuses the config. Whatever cannot
// be read has its default. It also reports whether the file says where the
// database is.
func LoadPlaces(path string) (*Config, bool) {
	cfg := DefaultConfig()
	data, err := ReadForCommand(path, maxCommandConfig)
	if err != nil {
		return cfg, false
	}
	places := struct {
		Server   ServerConfig   `json:"server"`
		Logging  LoggingConfig  `json:"logging"`
		Database DatabaseConfig `json:"database"`
	}{Server: cfg.Server, Logging: cfg.Logging}
	// What is wrong with the file is Load's to say. A value of the wrong type
	// is skipped, and the rest is still read.
	_ = json.Unmarshal(data, &places)
	cfg.Server, cfg.Logging = places.Server, places.Logging
	if places.Database.Path == "" {
		return cfg, false
	}
	cfg.Database.Path = places.Database.Path
	return cfg, true
}

func applyConfigServerEnv(cfg *Config) error {
	before := cfg.Server
	if value := os.Getenv("SEED_HTTPS_PORT"); value != "" {
		port, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("SEED_HTTPS_PORT must be an integer: %w", err)
		}
		cfg.Server.Port = port
	}
	if value := os.Getenv("SEED_PUBLIC_ORIGIN"); value != "" {
		cfg.Server.PublicOrigin = value
	}
	if value := os.Getenv("SEED_TLS_CERT_FILE"); value != "" {
		cfg.Server.CertFile = value
	}
	if value := os.Getenv("SEED_TLS_KEY_FILE"); value != "" {
		cfg.Server.KeyFile = value
	}
	if cfg.Server != before {
		cfg.environment = &environment{before: before, after: cfg.Server}
	}
	return nil
}

// environment is what the environment variables did to the settings of the server. They
// apply while they are set, so they are not saved. It is never changed, as copies share it.
type environment struct {
	before ServerConfig // of the settings file, or the default
	after  ServerConfig
}

// serverToSave is Server with what the settings file had in place of what came from the
// environment. A setting that was changed since is saved.
func (c *Config) serverToSave() ServerConfig {
	saved := c.Server
	if c.environment == nil {
		return saved
	}
	before, after := c.environment.before, c.environment.after
	if saved.Port == after.Port {
		saved.Port = before.Port
	}
	if saved.PublicOrigin == after.PublicOrigin {
		saved.PublicOrigin = before.PublicOrigin
	}
	if saved.CertFile == after.CertFile {
		saved.CertFile = before.CertFile
	}
	if saved.KeyFile == after.KeyFile {
		saved.KeyFile = before.KeyFile
	}
	return saved
}

// AnchorServerFiles has anchor make the paths of the certificate and its key absolute. That
// is no change of a setting, so a path from the environment is still not saved.
func (c *Config) AnchorServerFiles(anchor func(string) string) {
	anchored := func(s ServerConfig) ServerConfig {
		s.CertFile, s.KeyFile = anchor(s.CertFile), anchor(s.KeyFile)
		return s
	}
	c.Server = anchored(c.Server)
	if c.environment != nil {
		c.environment = &environment{before: anchored(c.environment.before), after: anchored(c.environment.after)}
	}
}

// Save writes the configuration to a JSON file at the specified path.
// This method acquires a read lock to prevent data races during marshaling.
func (c *Config) Save(path string) error {
	c.saving.Lock()
	defer c.saving.Unlock()
	data, err := c.Marshal()
	if err != nil {
		return err
	}
	if err = MayReplace(path); err != nil {
		return err
	}
	return writeFile(path, data)
}

// Marshal returns the JSON document Save writes, without what the environment
// set. A caller that must route the write through its own file-permission policy
// (the Windows service) writes these bytes itself.
func (c *Config) Marshal() ([]byte, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	saved := c.cloneFields()
	saved.Server = c.serverToSave()
	saved.Version = ConfigVersion
	data, err := json.MarshalIndent(saved, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal config JSON: %w", err)
	}
	return data, nil
}

// SaveWithBackup writes the configuration to a JSON file, creating a backup first.
// This method acquires a read lock to prevent data races during marshaling.
// Returns the backup info if a backup was created, or nil if the file didn't exist.
func (c *Config) SaveWithBackup(path, backupDir string, maxBackups int) (*BackupInfo, error) {
	// Create backup if file exists
	var backup *BackupInfo
	if _, err := os.Stat(path); err == nil {
		backupMgr := NewBackupManager(path, backupDir, maxBackups)
		backup, err = backupMgr.CreateBackup()
		if err != nil {
			return nil, fmt.Errorf("failed to create backup: %w", err)
		}
	}

	// Save the config
	if err := c.Save(path); err != nil {
		return backup, err
	}

	return backup, nil
}

// EnsureConfig handles first-boot setup and credential security.
// It checks for insecure default credentials and generates secure ones if needed.
// Returns SetupResult with credentials to display if they were generated.
//
// The function will:
// 1. Create config directory if it doesn't exist.
// 2. Load existing config or create default.
// 3. Check if using insecure default credentials (admin/seed).
// 4. Generate and persist secure credentials if needed.
func EnsureConfig(
	path string,
	checkDefaultPassword func(hash string) bool,
) (*Config, *SetupResult, error) {
	result := &SetupResult{}

	// Ensure config directory exists
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, nil, fmt.Errorf("failed to create config directory: %w", err)
		}
	}

	// Check if config file exists
	_, err := os.Stat(path)
	isFirstBoot := os.IsNotExist(err)
	result.IsFirstBoot = isFirstBoot

	// Load or create config
	cfg, err := Load(path)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to load config: %w", err)
	}

	needsSave := false

	// Check for insecure or missing credentials
	// Empty password hash = first boot, needs credential generation
	// Default password hash = insecure, needs credential generation
	if cfg.Auth.DefaultPasswordHash == "" ||
		(checkDefaultPassword != nil && checkDefaultPassword(cfg.Auth.DefaultPasswordHash)) {
		// Generate new secure credentials
		result.GeneratedCreds = true
		result.Username = cfg.Auth.DefaultUsername

		// Return error to signal caller needs to generate credentials
		return cfg, result, ErrInsecureCredentials
	}

	if needsSave && !isFirstBoot {
		if saveErr := cfg.Save(path); saveErr != nil {
			return nil, nil, fmt.Errorf("failed to save config: %w", saveErr)
		}
	}

	return cfg, result, nil
}
