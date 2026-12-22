package api

import (
	"net/http"
	"path/filepath"

	"github.com/MustardSeedNetworks/roots/pkg/buildinfo"
	"github.com/MustardSeedNetworks/roots/pkg/httpserver"

	"github.com/MustardSeedNetworks/seed/internal/version"
)

// BuildVersionResponse is GET /__version: the build metadata plus
// tlsFingerprint, the SHA-256 fingerprint of the certificate being served. The
// field is always present so the response shape is stable; it is empty before
// the listener is bound.
type BuildVersionResponse struct {
	version.BuildInfo

	TLSFingerprint string `json:"tlsFingerprint"`
}

// buildVersionHandler serves GET /__version. Unauthenticated by design:
// operators verify which binary is running without holding a session.
func (s *Server) buildVersionHandler() http.Handler {
	return buildinfo.Handler(version.Build, func() map[string]string {
		return map[string]string{
			"releaseTrain":         version.GetReleaseTrain(),
			"tlsFingerprint":       s.tlsFingerprintForResponse(),
			buildinfo.StartedAtKey: buildinfo.StartedAt(s.startedAt),
		}
	})
}

// activeCertPath returns the cert file path the server will use. Mirrors
// startHTTPS so the certificate download is the file actually served.
func (s *Server) activeCertPath() string {
	if s.config.Server.CertFile != "" {
		return s.config.Server.CertFile
	}
	return filepath.Join(s.certDir, httpserver.DefaultCertFileName)
}

// tlsFingerprintForResponse is the fingerprint of the certificate the listener
// serves now, or empty before it is bound, so /__version keeps one shape.
func (s *Server) tlsFingerprintForResponse() string {
	ln := s.listener.Load()
	if ln == nil {
		return ""
	}
	return ln.Fingerprint()
}
