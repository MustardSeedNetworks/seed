package api

import (
	"net/http"
	"path/filepath"

	"github.com/MustardSeedNetworks/foundation/pkg/buildinfo"
	"github.com/MustardSeedNetworks/foundation/pkg/httpserver"

	"github.com/MustardSeedNetworks/seed/internal/version"
)

// BuildVersionResponse is GET /__version: the build metadata plus
// tlsFingerprint, the SHA-256 fingerprint of the active TLS certificate. The
// field is always present so the response shape is stable; it is empty if the
// active certificate is missing or unreadable.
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
// startHTTPS so /__version reports the same cert that is actually served.
func (s *Server) activeCertPath() string {
	if s.config.Server.CertFile != "" {
		return s.config.Server.CertFile
	}
	return filepath.Join(s.certDir, httpserver.DefaultCertFileName)
}

// tlsFingerprintForResponse is the active certificate's fingerprint, or empty
// when it is missing or unreadable, so /__version keeps one shape and an empty
// value tells the operator to investigate.
func (s *Server) tlsFingerprintForResponse() string {
	fp, err := s.tlsFingerprint.Get(s.activeCertPath())
	if err != nil {
		return ""
	}
	return fp
}
