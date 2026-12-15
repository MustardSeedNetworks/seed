package api

// Trust this certificate (D-SEED-125): the browser downloads the certificate
// Seed generated for this host and the browser's own operating system
// installs it, with the person approving there. Seed needs no privilege and
// the browser may be on another machine. The route is public, like
// /__version: the certificate is what every TLS handshake already sends, and
// the warning it clears is shown before anyone signs in.

import (
	"errors"
	"net/http"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"
	"github.com/MustardSeedNetworks/foundation/pkg/httpserver"
	"github.com/MustardSeedNetworks/foundation/pkg/truststore"
)

// certificateProduct names the macOS profile and the downloaded files.
const certificateProduct = "Seed"

// handleCertificateDownload serves the active certificate as a macOS
// configuration profile (?format=macos) or a .crt (?format=crt). It refuses a
// certificate Seed did not generate: an operator's CA-issued certificate is
// trusted through its CA, and making its leaf a root would trust the wrong
// thing.
func (s *Server) handleCertificateDownload(w http.ResponseWriter, r *http.Request) {
	d, err := truststore.NewDownload(
		s.activeCertPath(), SelfSignedCertOptions(), r.URL.Query().Get("format"), certificateProduct,
	)
	switch {
	case err == nil:
		d.Write(w)
	case errors.Is(err, truststore.ErrDownloadFormat):
		writeErr(w, r, localErr(r, apierr.InvalidInput,
			"errors.certificate.formatInvalid", "errors.certificate.formatInvalidHint").WithField("format"))
	case errors.Is(err, httpserver.ErrNotTrustable):
		writeErr(w, r, localErr(r, apierr.Precondition,
			"errors.certificate.notTrustable", "errors.certificate.notTrustableHint").WithCause(err))
	default:
		writeErr(w, r, internalErr(r, err, "errors.certificate.readFailed"))
	}
}
