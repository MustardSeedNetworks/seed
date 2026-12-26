package snmp

// session.go holds the credential set an SNMP exchange runs with.
//
// These fields used to live on config.SNMPConfig, which meant the community
// strings and v3 passwords a walk put on the wire were also the ones written
// to seed.json in plaintext and handed back to any client that read the
// settings API (#1799). They are two different things: the transport settings
// (port, timeout, retries, bulk size) are operator configuration and belong in
// the file, while the credentials are resolved from the encrypted vault at use
// time and never persisted. Splitting the type is what stops the second from
// following the first into the config file again.

import (
	"github.com/MustardSeedNetworks/seed/internal/config"
)

// Session is the resolved credentials plus transport settings for one SNMP
// exchange. It is built per exchange by a credential resolver, carries
// plaintext secrets, and must not be stored.
type Session struct {
	// SNMPConfig supplies port, timeout, retries and bulk size from the
	// operator's file configuration.
	config.SNMPConfig

	// Communities are the v1/v2c communities to try, in order.
	Communities []Community

	// V3Credentials are the v3 credentials to try, in order. They are tried
	// before Communities.
	V3Credentials []V3Credential

	// Incomplete is set if the vault holds a credential that could not be read, so a
	// device may stay silent only because it was not asked with that one.
	Incomplete bool
}

// SNMP version names, in the spelling the polling target and the credential
// vault use, so a credential a sweep succeeded with can be written to a target
// without a translation table in between.
const (
	VersionV2c = "v2c"
	VersionV3  = "v3"
)

// Community is one decrypted v1/v2c community together with the identity of
// the vault row it was read from.
//
// The id is carried because a caller has to be able to say WHICH stored
// credential a device answered: two rows may hold the same community string,
// so the string cannot name the row, and a polling target references
// device_credentials(client_id, id) rather than a secret.
type Community struct {
	// ID is the device_credentials row id. It is empty for a session that
	// was not resolved from the vault, which is what the tests and the
	// file-config path build.
	ID string
	// String is the community string put on the wire. It is a secret.
	String string
}

// CredentialRef names the credential a sweep succeeded with. It carries no
// secret: the id identifies the vault row and the version says which of the
// two credential kinds answered.
type CredentialRef struct {
	// ID is the device_credentials row id, empty when the session carried
	// no identity.
	ID string
	// Version is VersionV2c or VersionV3, empty when nothing answered.
	Version string
}

// V3Credential is one decrypted SNMPv3 identity.
type V3Credential struct {
	// ID is the device_credentials row id, empty when the session was not
	// resolved from the vault.
	ID string
	// Name identifies the credential in logs and errors. It never carries a secret.
	Name string
	// Username is the USM security name.
	Username string
	// AuthProtocol is "SHA", "SHA224", "SHA256", "SHA384", "SHA512", the
	// deprecated "MD5", or "" for noAuth.
	AuthProtocol string
	// AuthPassword is the authentication passphrase in plaintext.
	AuthPassword string
	// PrivProtocol is "DES", "AES", "AES192", "AES256", or "" for noPriv.
	PrivProtocol string
	// PrivPassword is the privacy passphrase in plaintext.
	PrivPassword string
	// ContextName is the optional SNMP context.
	ContextName string
	// SecurityLevel is "noAuthNoPriv", "authNoPriv" or "authPriv".
	SecurityLevel string
}

// NewSession builds a session over the operator's transport settings. A nil
// transport yields the zero settings, which the client builders fill from
// their own defaults.
func NewSession(transport *config.SNMPConfig) *Session {
	s := &Session{}
	if transport != nil {
		s.SNMPConfig = config.SNMPConfig{
			Timeout:        transport.Timeout,
			Retries:        transport.Retries,
			Port:           transport.Port,
			MaxRepetitions: transport.MaxRepetitions,
		}
	}
	return s
}

// Pinned returns a copy of the session holding only the credential ref names,
// so an exchange with a device that already answered sends nothing else. It
// reports false when ref names no credential the session still holds.
func (s *Session) Pinned(ref CredentialRef) (*Session, bool) {
	if ref.ID == "" {
		return nil, false
	}
	pinned := &Session{SNMPConfig: s.SNMPConfig}
	switch ref.Version {
	case VersionV3:
		for _, c := range s.V3Credentials {
			if c.ID == ref.ID {
				pinned.V3Credentials = []V3Credential{c}
				return pinned, true
			}
		}
	case VersionV2c:
		for _, c := range s.Communities {
			if c.ID == ref.ID {
				pinned.Communities = []Community{c}
				return pinned, true
			}
		}
	}
	return nil, false
}
