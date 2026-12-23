package api_test

import (
	"crypto/tls"
	"crypto/x509"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver"
	"github.com/MustardSeedNetworks/roots/pkg/truststore"

	"github.com/MustardSeedNetworks/seed/internal/api"
)

// TestEnsureSelfSignedCertServesNoAuthority verifies the certificate Seed
// serves is no authority itself, so its key cannot sign another one, and that
// the authority stored with it is one install-ca trusts: limited to this
// host's own names.
func TestEnsureSelfSignedCertServesNoAuthority(t *testing.T) {
	// The pair is written to "certs/" relative to the working directory.
	t.Chdir(t.TempDir())

	certFile, keyFile, err := api.EnsureSelfSignedCert()
	if err != nil {
		t.Fatalf("EnsureSelfSignedCert: %v", err)
	}
	pair, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		t.Fatalf("load the generated pair: %v", err)
	}
	if pair.Leaf.IsCA || pair.Leaf.KeyUsage&x509.KeyUsageCertSign != 0 {
		t.Error("the served certificate can sign other certificates")
	}

	authority, err := truststore.ValidateCertFile(certFile)
	if err != nil {
		t.Fatalf("ValidateCertFile: %v", err)
	}
	if err = httpserver.CheckTrustAnchor(authority, api.SelfSignedCertOptions()); err != nil {
		t.Errorf("install-ca refuses the authority: %v", err)
	}
	if err = pair.Leaf.CheckSignatureFrom(authority); err != nil {
		t.Errorf("the authority did not sign the served certificate: %v", err)
	}
}
