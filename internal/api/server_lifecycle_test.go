package api_test

import (
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/api"
)

// TestEnsureSelfSignedCertIsCAEligible verifies the generated self-signed
// cert carries IsCA=true and KeyUsageCertSign so it can be installed into
// the OS trust store by `seed install-ca`, and that it can vouch for nothing
// but Seed once it is: critical name constraints limited to its own names and
// the loopback addresses, and a zero path length.
func TestEnsureSelfSignedCertIsCAEligible(t *testing.T) {
	// The pair is written to "certs/" relative to CWD. Use a temp
	// directory so the test does not litter the repo and runs hermetically.
	// t.Chdir restores the original directory automatically.
	dir := t.TempDir()
	t.Chdir(dir)

	certFile, keyFile, err := api.EnsureSelfSignedCert()
	if err != nil {
		t.Fatalf("EnsureSelfSignedCert: %v", err)
	}
	if certFile == "" || keyFile == "" {
		t.Fatalf("empty paths: cert=%q key=%q", certFile, keyFile)
	}

	pemBytes, readErr := os.ReadFile(filepath.Join(dir, certFile))
	if readErr != nil {
		t.Fatalf("read generated cert: %v", readErr)
	}
	block, _ := pem.Decode(pemBytes)
	if block == nil || block.Type != "CERTIFICATE" {
		t.Fatalf("PEM decode: block=%v", block)
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatalf("parse certificate: %v", err)
	}

	if !cert.IsCA {
		t.Error("expected cert.IsCA = true so the cert can act as a root")
	}
	if !cert.BasicConstraintsValid {
		t.Error("expected BasicConstraintsValid = true")
	}
	if cert.KeyUsage&x509.KeyUsageCertSign == 0 {
		t.Error("expected KeyUsageCertSign so the cert can sign certificates as a root")
	}
	if cert.KeyUsage&x509.KeyUsageDigitalSignature == 0 {
		t.Error("expected KeyUsageDigitalSignature to remain set for TLS handshake")
	}
	if !cert.PermittedDNSDomainsCritical || !slices.Equal(cert.PermittedDNSDomains, cert.DNSNames) {
		t.Errorf("DNS constraints = %v (critical %t), want exactly the SANs %v",
			cert.PermittedDNSDomains, cert.PermittedDNSDomainsCritical, cert.DNSNames)
	}
	if len(cert.PermittedIPRanges) != len(cert.IPAddresses) {
		t.Errorf("IP constraints = %v, want one per SAN address %v", cert.PermittedIPRanges, cert.IPAddresses)
	}
	if !cert.MaxPathLenZero {
		t.Error("expected a zero path length so a trusted copy cannot sign another CA")
	}
	// Self-signed: Subject must equal Issuer (DER-encoded comparison).
	if string(cert.RawSubject) != string(cert.RawIssuer) {
		t.Error("expected Subject == Issuer for a self-signed root")
	}
}
