package config

import (
	"errors"
	"strings"
)

const (
	// encryptedPrefix identifies encrypted values in config.
	encryptedPrefix = "enc:"
)

// ErrInvalidCiphertext is a stored secret this install's credential key does
// not open. The text reaches the operator, as a polling target's last error for
// one, so it says what to do.
var ErrInvalidCiphertext = errors.New("the stored secret cannot be decrypted with this install's credential key " +
	"and must be entered again")

// ErrSealedInput refuses an encrypted value entered where the secret itself
// belongs.
var ErrSealedInput = errors.New("the value is already encrypted; enter the secret itself")

// IsEncrypted checks if a credential value is encrypted.
func IsEncrypted(value string) bool {
	return strings.HasPrefix(value, encryptedPrefix)
}

// InitCredentialKeyring loads or creates the credential DEK keyring in dir
// (ADR-0015). Every startup path must call it before any credential is sealed
// or opened, and must not start when it fails: the error is a [*KeyringError].
func (c *Config) InitCredentialKeyring(dir string) error {
	kr, err := LoadOrCreateKeyring(dir)
	if err != nil {
		return err
	}
	c.credentialKeyring = kr
	return nil
}

// CredentialKeyring exposes the credential DEK keyring so components that
// decrypt stored secrets at use time — the SNMP poller's credential resolver —
// share the one keyring rather than each loading their own. Without one it
// fails: a key made up here would be gone at the next start, and every secret
// sealed with it too (#4384).
func (c *Config) CredentialKeyring() (*Keyring, error) {
	if c.credentialKeyring == nil {
		return nil, ErrKeyringUnavailable
	}
	return c.credentialKeyring, nil
}

// SecretNeedsReentry reports whether stored holds a secret that cannot be
// decrypted, so it is of no use until the operator enters it again. A value
// without the `enc:` prefix was put in the file in plaintext and is usable.
func (c *Config) SecretNeedsReentry(stored string) bool {
	if !IsEncrypted(stored) || c.credentialKeyring == nil {
		return false
	}
	_, err := c.credentialKeyring.DecryptValue(stored)
	return err != nil
}
