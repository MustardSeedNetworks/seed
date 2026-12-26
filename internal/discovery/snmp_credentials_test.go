package discovery_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/polling"
	"github.com/MustardSeedNetworks/seed/internal/protocols/snmp"
)

type fakeClients struct {
	ids []string
	err error
}

func (f fakeClients) ListClientIDs(context.Context) ([]string, error) { return f.ids, f.err }

type fakeVault struct {
	byClient map[string][]*polling.Credentials
	err      error
}

func (f fakeVault) List(_ context.Context, clientID string) ([]*polling.Credentials, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.byClient[clientID], nil
}

// fakeDecrypter reverses the "enc:" prefix the fixtures use, so a test that
// forgets to decrypt shows up as a literal "enc:..." on the sweep list rather
// than passing.
type fakeDecrypter struct{ err error }

func (f fakeDecrypter) DecryptValue(encrypted string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return "plain-" + encrypted, nil
}

func newProvider(t *testing.T, clients fakeClients, vault fakeVault) *discovery.VaultSNMPCredentials {
	t.Helper()
	p, err := discovery.NewVaultSNMPCredentials(clients, vault, fakeDecrypter{}, &config.SNMPConfig{
		Timeout: 3 * time.Second, Retries: 2, Port: 161, MaxRepetitions: 10,
	})
	require.NoError(t, err)
	return p
}

func TestVaultSNMPCredentialsResolvesTheOneClient(t *testing.T) {
	p := newProvider(t,
		fakeClients{ids: []string{"acme"}},
		fakeVault{byClient: map[string][]*polling.Credentials{
			"acme": {
				{ID: "c1", Name: "v2c", Kind: polling.CredentialKindV2c, SNMPCommunityCT: "community"},
				{
					ID: "c2", Name: "v3", Kind: polling.CredentialKindV3, SNMPv3User: "operator",
					SNMPv3AuthCT: "auth", SNMPv3PrivCT: "priv",
					SNMPv3AuthProto: "SHA256", SNMPv3PrivProto: "AES256",
					SecurityLevel: "authPriv",
				},
				// Login credentials are not SNMP ones and the sweep skips them.
				{ID: "c3", Name: "ssh", Kind: polling.CredentialKindSSH, SSHUser: "backup", SSHPasswordCT: "pw"},
				{ID: "c4", Name: "winrm", Kind: polling.CredentialKindWinRM, WinRMUser: "inv", WinRMPasswordCT: "pw"},
			},
		}},
	)

	got, err := p.SNMPSession(context.Background())
	require.NoError(t, err)

	// The vault row id rides with each credential: a device that answers is
	// promoted to a polling target referencing that row, and the community
	// string cannot name it — two rows may hold the same one (seed#2692).
	require.Equal(t,
		[]snmp.Community{{ID: "c1", String: "plain-community"}}, got.Communities)
	require.Len(t, got.V3Credentials, 1)
	require.Equal(t, snmp.V3Credential{
		ID:            "c2",
		Name:          "v3",
		Username:      "operator",
		AuthProtocol:  "SHA256",
		AuthPassword:  "plain-auth",
		PrivProtocol:  "AES256",
		PrivPassword:  "plain-priv",
		SecurityLevel: "authPriv",
	}, got.V3Credentials[0])

	// Transport settings come from the file config; credentials never do.
	require.Equal(t, 3*time.Second, got.Timeout)
	require.Equal(t, 161, got.Port)
	require.Equal(t, uint32(10), got.MaxRepetitions)
}

// The operator's max_repetitions reaches the walk. It used to be overwritten
// by the collector's own default on every collection.
func TestVaultSNMPCredentialsKeepsOperatorMaxRepetitions(t *testing.T) {
	p, err := discovery.NewVaultSNMPCredentials(
		fakeClients{ids: []string{"acme"}}, fakeVault{}, fakeDecrypter{},
		&config.SNMPConfig{MaxRepetitions: 25},
	)
	require.NoError(t, err)

	got, err := p.SNMPSession(context.Background())
	require.NoError(t, err)
	require.Equal(t, uint32(25), got.MaxRepetitions)
	require.False(t, got.Incomplete)
}

func TestVaultSNMPCredentialsRefusesMoreThanOneClient(t *testing.T) {
	p := newProvider(t,
		fakeClients{ids: []string{"acme", "globex"}},
		fakeVault{byClient: map[string][]*polling.Credentials{
			"acme": {{ID: "c1", Kind: polling.CredentialKindV2c, SNMPCommunityCT: "community"}},
		}},
	)

	_, err := p.SNMPSession(context.Background())
	require.ErrorIs(t, err, discovery.ErrDiscoveryTenantAmbiguous)
	require.Contains(t, err.Error(), "2 clients exist")
}

func TestVaultSNMPCredentialsRefusesNoClient(t *testing.T) {
	p := newProvider(t, fakeClients{}, fakeVault{})

	_, err := p.SNMPSession(context.Background())
	require.ErrorIs(t, err, discovery.ErrDiscoveryTenantAmbiguous)
}

// An empty vault is not an error: the deployment simply has no SNMP credential
// yet. It must not produce a community either — the caller skips the probe.
func TestVaultSNMPCredentialsEmptyVaultYieldsNoCredential(t *testing.T) {
	p := newProvider(t, fakeClients{ids: []string{"acme"}}, fakeVault{})

	got, err := p.SNMPSession(context.Background())
	require.NoError(t, err)
	require.Empty(t, got.Communities)
	require.Empty(t, got.V3Credentials)
}

// onlyDecrypts opens one ciphertext, as after a key was lost and one
// credential entered again.
type onlyDecrypts string

func (o onlyDecrypts) DecryptValue(encrypted string) (string, error) {
	if encrypted != string(o) {
		return "", errors.New("sealed with another key")
	}
	return "readable", nil
}

func TestVaultSNMPCredentialsUsesTheReadableOnes(t *testing.T) {
	p, err := discovery.NewVaultSNMPCredentials(
		fakeClients{ids: []string{"acme"}},
		fakeVault{byClient: map[string][]*polling.Credentials{"acme": {
			{ID: "c1", Kind: polling.CredentialKindV2c, SNMPCommunityCT: "lost"},
			{ID: "c2", Kind: polling.CredentialKindV2c, SNMPCommunityCT: "entered again"},
		}}},
		onlyDecrypts("entered again"),
		&config.SNMPConfig{},
	)
	require.NoError(t, err)

	session, err := p.SNMPSession(context.Background())
	require.NoError(t, err)
	require.Len(t, session.Communities, 1)
	require.Equal(t, "c2", session.Communities[0].ID)
	require.True(t, session.Incomplete, "so silence says nothing")
}

func TestVaultSNMPCredentialsPropagatesDecryptFailure(t *testing.T) {
	p, err := discovery.NewVaultSNMPCredentials(
		fakeClients{ids: []string{"acme"}},
		fakeVault{byClient: map[string][]*polling.Credentials{
			"acme": {{ID: "c1", Kind: polling.CredentialKindV2c, SNMPCommunityCT: "community"}},
		}},
		fakeDecrypter{err: errors.New("wrong key version")},
		&config.SNMPConfig{},
	)
	require.NoError(t, err)

	_, err = p.SNMPSession(context.Background())
	require.ErrorContains(t, err, "credential c1: community")
}

func TestNewVaultSNMPCredentialsRequiresEveryDependency(t *testing.T) {
	clients := fakeClients{ids: []string{"acme"}}
	vault := fakeVault{}

	for name, build := range map[string]func() error{
		"no clients": func() error {
			_, err := discovery.NewVaultSNMPCredentials(nil, vault, fakeDecrypter{}, nil)
			return err
		},
		"no vault": func() error {
			_, err := discovery.NewVaultSNMPCredentials(clients, nil, fakeDecrypter{}, nil)
			return err
		},
		"no decrypter": func() error {
			_, err := discovery.NewVaultSNMPCredentials(clients, vault, nil, nil)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			require.ErrorIs(t, build(), discovery.ErrDiscoveryTenantAmbiguous)
		})
	}
}
