package wmi

import (
	"crypto/tls"
	"crypto/x509"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestCheckPinRejectsEmptyOrMissingPin is the guard behind InsecureSkipVerify
// (ADR-0034). An empty pin and a missing one (the zero Endpoint field) must
// both refuse the leaf, or the handshake would accept whatever certificate
// answered.
func TestCheckPinRejectsEmptyOrMissingPin(t *testing.T) {
	leaf := &x509.Certificate{Raw: []byte("presented-leaf")}
	cs := tls.ConnectionState{PeerCertificates: []*x509.Certificate{leaf}}
	want := Fingerprint(leaf.Raw)

	t.Run("empty", func(t *testing.T) {
		var unconfirmed *CertUnconfirmedError
		require.ErrorAs(t, checkPin(cs, ""), &unconfirmed)
		require.Equal(t, want, unconfirmed.Fingerprint)
	})

	t.Run("missing", func(t *testing.T) {
		var endpoint Endpoint // PinnedCert was never set
		var unconfirmed *CertUnconfirmedError
		require.ErrorAs(t, checkPin(cs, endpoint.PinnedCert), &unconfirmed)
		require.Equal(t, want, unconfirmed.Fingerprint)
	})

	t.Run("pinned leaf", func(t *testing.T) {
		require.NoError(t, checkPin(cs, want))
	})
}

func TestALinkLocalHostKeepsItsZone(t *testing.T) {
	t.Parallel()
	for _, zone := range []string{"en0", "14", "Ethernet 2"} {
		to, err := url.Parse(NewClient(Endpoint{Host: "fe80::9%" + zone, Port: 5986}).endpoint)
		require.NoError(t, err)
		require.Equal(t, "fe80::9%"+zone, to.Hostname())
		require.Equal(t, "5986", to.Port())
	}
}

func TestVerifyPinnedLeafRejectsEmptyPin(t *testing.T) {
	cfg := verifyPinnedLeaf("winrm.example", "")
	require.True(t, cfg.InsecureSkipVerify)
	require.Equal(t, uint16(tls.VersionTLS12), cfg.MinVersion)

	leaf := &x509.Certificate{Raw: []byte("presented-leaf")}
	var unconfirmed *CertUnconfirmedError
	require.ErrorAs(t, cfg.VerifyConnection(tls.ConnectionState{
		PeerCertificates: []*x509.Certificate{leaf},
	}), &unconfirmed)
	require.Equal(t, Fingerprint(leaf.Raw), unconfirmed.Fingerprint)
}
