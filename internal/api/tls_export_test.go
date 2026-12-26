package api

import (
	"context"
	"net/http"
	"path/filepath"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver"
	"github.com/MustardSeedNetworks/roots/pkg/passkey"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

// CompleteWebAuthnLoginForTest exercises finalization after protocol verification.
func CompleteWebAuthnLoginForTest(
	s *Server, w http.ResponseWriter, r *http.Request, username string, credential *webauthn.Credential,
) {
	s.completeWebAuthnLogin(w, r, username, credential)
}

// EnsureSelfSignedCert generates the self-signed pair startHTTPS would, in the
// working directory's certs/, and returns its paths, so a test can trust the
// certificate before the listener is up.
func EnsureSelfSignedCert() (string, string, error) {
	certFile := filepath.Join(selfSignedCertDir, httpserver.DefaultCertFileName)
	keyFile := filepath.Join(selfSignedCertDir, httpserver.DefaultKeyFileName)
	// securedir refuses a relative path, so the pair is made at the absolute
	// one; the caller gets the working-directory-relative names.
	absCert, err := filepath.Abs(certFile)
	if err != nil {
		return "", "", err
	}
	absKey, err := filepath.Abs(keyFile)
	if err != nil {
		return "", "", err
	}
	if _, err = httpserver.EnsureCertificate(nil, absCert, absKey, SelfSignedCertOptions()); err != nil {
		return "", "", err
	}
	return certFile, keyFile, nil
}

// StartHTTPSForTest starts the production TLS listener with a focused handler.
func (s *Server) StartHTTPSForTest(handler http.Handler, initialized chan<- struct{}) error {
	close(initialized)
	return s.startHTTPS(&http.Server{Handler: handler, ReadHeaderTimeout: time.Minute}, func() {})
}

// ShutdownHTTPSForTest stops the focused production listener.
func (s *Server) ShutdownHTTPSForTest(ctx context.Context) error {
	return s.drainHTTP(ctx)
}

// PasskeysEnabledForTest reports whether the bound listener initialized passkeys.
func (s *Server) PasskeysEnabledForTest() bool {
	return s.passkeys != nil
}

// SetPasskeyServiceForTest installs the passkey service the HTTPS listener
// would otherwise build at bind time.
func (s *Server) SetPasskeyServiceForTest(service *passkey.Service) {
	s.passkeys = service
}

// ExportPasskeyConfigFromServer exposes relying-party derivation for testing.
func ExportPasskeyConfigFromServer(cfg *config.Config, listenerPort int) passkey.Config {
	return passkeyConfigFromServer(cfg, listenerPort)
}
