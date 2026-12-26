package config_test

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

// versionedPrefix is the on-the-wire prefix for DEK-encrypted credentials.
const versionedPrefix = "enc:v1:"

func newKeyedConfig(t *testing.T, dir string) *config.Config {
	t.Helper()
	cfg := &config.Config{}
	if err := cfg.InitCredentialKeyring(dir); err != nil {
		t.Fatalf("InitCredentialKeyring failed: %v", err)
	}
	return cfg
}

// keyringOf returns the config's credential keyring, which is the path
// production takes: the vault and the SNMP resolver both encrypt and decrypt
// through it.
func keyringOf(t *testing.T, cfg *config.Config) *config.Keyring {
	t.Helper()
	kr, err := cfg.CredentialKeyring()
	if err != nil {
		t.Fatalf("CredentialKeyring failed: %v", err)
	}
	return kr
}

func TestCredentialKeyringRoundtrip(t *testing.T) {
	cfg := newKeyedConfig(t, t.TempDir())

	enc, err := keyringOf(t, cfg).EncryptValue("s3cr3t-snmp-pass")
	if err != nil {
		t.Fatalf("EncryptValue failed: %v", err)
	}
	if !strings.HasPrefix(enc, versionedPrefix) {
		t.Fatalf("ciphertext should carry versioned prefix %q, got %q", versionedPrefix, enc)
	}

	got, err := keyringOf(t, cfg).DecryptValue(enc)
	if err != nil {
		t.Fatalf("DecryptValue failed: %v", err)
	}
	if got != "s3cr3t-snmp-pass" {
		t.Fatalf("roundtrip mismatch: got %q", got)
	}
}

// TestCredentialKeyringPersistsAcrossReload proves the DEK is persisted to the
// key file (not regenerated) so ciphertext survives a process restart.
func TestCredentialKeyringPersistsAcrossReload(t *testing.T) {
	dir := t.TempDir()
	cfg1 := newKeyedConfig(t, dir)

	enc, err := keyringOf(t, cfg1).EncryptValue("persist-me")
	if err != nil {
		t.Fatalf("encrypt failed: %v", err)
	}

	// A fresh Config pointed at the same dir must decrypt the prior ciphertext.
	cfg2 := newKeyedConfig(t, dir)
	got, err := keyringOf(t, cfg2).DecryptValue(enc)
	if err != nil {
		t.Fatalf("decrypt after reload failed: %v", err)
	}
	if got != "persist-me" {
		t.Fatalf("reload roundtrip mismatch: got %q", got)
	}
}

// TestCredentialKeyFilePerms verifies the key file is created 0600.
func TestCredentialKeyFilePerms(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a file has no owner-only mode on Windows; its directory's access list protects it")
	}
	dir := t.TempDir()
	_ = newKeyedConfig(t, dir)

	info, err := os.Stat(filepath.Join(dir, "credential.key"))
	if err != nil {
		t.Fatalf("key file not created: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("key file perms = %o, want 0600", perm)
	}
}

// TestCredentialKeyEnvOverride verifies SEED_CREDENTIAL_KEY supplies the master
// and is never written to the key file.
func TestCredentialKeyEnvOverride(t *testing.T) {
	dir := t.TempDir()

	master := make([]byte, 32)
	if _, err := rand.Read(master); err != nil {
		t.Fatalf("rand: %v", err)
	}
	t.Setenv("SEED_CREDENTIAL_KEY", base64.StdEncoding.EncodeToString(master))

	cfg := newKeyedConfig(t, dir)
	enc, err := keyringOf(t, cfg).EncryptValue("byo-kms")
	if err != nil {
		t.Fatalf("encrypt failed: %v", err)
	}

	// The persisted key file must NOT contain the env-supplied master.
	raw, err := os.ReadFile(filepath.Join(dir, "credential.key"))
	if err != nil {
		t.Fatalf("read key file: %v", err)
	}
	var file struct {
		Master string `json:"master"`
	}
	if unmarshalErr := json.Unmarshal(raw, &file); unmarshalErr != nil {
		t.Fatalf("parse key file: %v", unmarshalErr)
	}
	if file.Master != "" {
		t.Fatalf("env-supplied master must not be written to disk, found %q", file.Master)
	}

	// Reload from env + on-disk salts must still decrypt.
	cfg2 := newKeyedConfig(t, dir)
	got, err := keyringOf(t, cfg2).DecryptValue(enc)
	if err != nil {
		t.Fatalf("decrypt after env reload failed: %v", err)
	}
	if got != "byo-kms" {
		t.Fatalf("env reload roundtrip mismatch: got %q", got)
	}
}

// TestUnusableKeyringIsRefused pins #4384: each cause is an error that names
// the file and the fix, and the file is left as it was.
func TestUnusableKeyringIsRefused(t *testing.T) {
	noMaster := `{"active":1,"versions":[{"version":1,"salt":"AAAAAAAAAAAAAAAAAAAAAA==","kdf":"hkdf-sha256"}]}`
	for name, tc := range map[string]struct {
		file, env, want string
	}{
		"half written":        {file: `{"active":1,"mas`, want: "seed restore FILE"},
		"empty":               {file: "", want: "seed restore FILE"},
		"key was in the env":  {file: noMaster, want: "Set SEED_CREDENTIAL_KEY"},
		"malformed env value": {file: noMaster, env: "not base64!", want: "Set SEED_CREDENTIAL_KEY"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, config.KeyringFileName)
			if err := os.WriteFile(path, []byte(tc.file), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("SEED_CREDENTIAL_KEY", tc.env)

			requireRefusedKeyring(t, dir, path, tc.want)
			if got, err := os.ReadFile(path); err != nil || string(got) != tc.file {
				t.Errorf("the key file changed (%v)", err)
			}
		})
	}
}

// requireRefusedKeyring fails unless loading the keyring in dir is refused with
// every one of wants in the message, leaving no keyring behind.
func requireRefusedKeyring(t *testing.T, dir string, wants ...string) {
	t.Helper()
	cfg := config.DefaultConfig()
	err := cfg.InitCredentialKeyring(dir)
	if _, ok := errors.AsType[*config.KeyringError](err); !ok {
		t.Fatalf("error = %v, want a KeyringError", err)
	}
	for _, want := range wants {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
	if _, err = cfg.CredentialKeyring(); !errors.Is(err, config.ErrKeyringUnavailable) {
		t.Errorf("a keyring is available after the refusal (%v)", err)
	}
}

// TestKeyringThatCannotBeCreatedIsRefused covers a config directory that is
// not one, which fails the same way on every platform and as root.
func TestKeyringThatCannotBeCreatedIsRefused(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := config.LoadOrCreateKeyring(dir); err == nil || !strings.Contains(err.Error(), "read and write") {
		t.Errorf("error = %v, want one about access", err)
	}
}

// TestCopyKeepsTheRunningKeyring pins the backup restore in #4384: the config
// read from disk has no keyring, and copying that over the live one left every
// later secret sealed with a key that was never saved.
func TestCopyKeepsTheRunningKeyring(t *testing.T) {
	live := newKeyedConfig(t, t.TempDir())
	want := keyringOf(t, live)
	live.CopyFieldsFrom(config.DefaultConfig())
	if got := keyringOf(t, live); got != want {
		t.Error("the live config lost its keyring")
	}
}
