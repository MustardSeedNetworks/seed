// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"errors"
	"fmt"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// errNotListening reports a reload asked of a server with no HTTPS listener.
var errNotListening = errors.New("the HTTPS listener is not bound")

// ReloadCertificate reads the certificate files now and serves them to the
// next handshake if they load and check out; otherwise the previous pair keeps
// serving and the error is returned. Open connections keep the pair they
// handshook with. The listener also reloads on its own when the files change
// on disk; this is the immediate path, for SIGHUP.
func (s *Server) ReloadCertificate() error {
	ln := s.listener.Load()
	if ln == nil {
		return errNotListening
	}
	if err := ln.Reload(); err != nil {
		return fmt.Errorf("reload the TLS certificate: %w", err)
	}
	logging.GetLogger().Info("Serving the TLS certificate from disk",
		"event", "tls.certificate.reloaded", "fingerprint", ln.Fingerprint())
	return nil
}
