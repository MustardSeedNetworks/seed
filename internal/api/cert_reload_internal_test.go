// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

// writeCertPair writes a fresh self-signed pair for commonName and returns its
// fingerprint.
func writeCertPair(t *testing.T, certFile, keyFile, commonName string) string {
	t.Helper()
	pair, err := httpserver.SelfSignedCertificate(httpserver.CertOptions{
		CommonName: commonName, DNSNames: []string{"localhost"},
	})
	if err != nil {
		t.Fatal(err)
	}
	key, err := x509.MarshalPKCS8PrivateKey(pair.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: pair.Certificate[0]})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key})
	if err = os.WriteFile(certFile, certPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(keyFile, keyPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	return httpserver.Fingerprint(pair.Certificate[0])
}

// servesPin reports whether a new handshake to addr is served the certificate
// with fingerprint pin.
func servesPin(t *testing.T, addr, pin string) bool {
	t.Helper()
	dialer := &tls.Dialer{Config: httpserver.PinnedClientConfig(pin)}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// A certificate replaced on disk is served to the next handshake without a
// restart once ReloadCertificate (SIGHUP) runs, and /__version reports it.
func TestReplacedCertificateIsServedWithoutARestart(t *testing.T) {
	dir := t.TempDir()
	certFile, keyFile := filepath.Join(dir, "op.crt"), filepath.Join(dir, "op.key")
	first := writeCertPair(t, certFile, keyFile, "first.example")

	cfg := config.DefaultConfig()
	cfg.Server.Port = 0
	cfg.Server.CertFile, cfg.Server.KeyFile = certFile, keyFile
	s, err := NewServer(Deps{Config: cfg, ConfigPath: filepath.Join(dir, "seed.json"), CertDir: t.TempDir()})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	t.Cleanup(s.Close)

	if !errors.Is(s.ReloadCertificate(), errNotListening) {
		t.Error("ReloadCertificate before the listener is bound did not report errNotListening")
	}

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- s.startHTTPS(&http.Server{Handler: http.NotFoundHandler(), ReadHeaderTimeout: time.Minute}, func() {})
	}()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.drainHTTP(ctx)
		<-serveErr
	})
	deadline := time.Now().Add(10 * time.Second)
	for s.listener.Load() == nil {
		if time.Now().After(deadline) {
			t.Fatal("the HTTPS listener was never bound")
		}
		time.Sleep(10 * time.Millisecond)
	}
	addr := s.listener.Load().Addr().String()

	if !servesPin(t, addr, first) {
		t.Fatal("the first certificate is not served")
	}
	if got := s.tlsFingerprintForResponse(); got != first {
		t.Fatalf("/__version fingerprint %s, want %s", got, first)
	}

	second := writeCertPair(t, certFile, keyFile, "second.example")
	if err = s.ReloadCertificate(); err != nil {
		t.Fatalf("ReloadCertificate: %v", err)
	}
	if !servesPin(t, addr, second) || servesPin(t, addr, first) {
		t.Error("a new handshake after the reload is not served the renewed certificate")
	}
	if got := s.tlsFingerprintForResponse(); got != second {
		t.Errorf("/__version fingerprint %s after the reload, want the renewed %s", got, second)
	}

	// A broken pair is refused and the renewed one keeps serving.
	if err = os.WriteFile(keyFile, []byte("not a key"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err = s.ReloadCertificate(); err == nil {
		t.Error("ReloadCertificate accepted a broken key")
	}
	if !servesPin(t, addr, second) {
		t.Error("the renewed certificate stopped serving after a failed reload")
	}
}
