// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"crypto/tls"
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/api"
)

// certificateAtStart asks the code that loads the certificate when the daemon
// starts: it makes a new pair when it distrusts the one it finds.
func (in *opsInstall) certificateAtStart() tls.Certificate {
	in.t.Helper()
	pair, err := httpserver.EnsureCertificate(nil, in.certFile, in.keyFile, api.SelfSignedCertOptions())
	require.NoError(in.t, err)
	return pair
}

// TestRestoreBringsTheCertificateBack: browsers that trust the certificate
// warn when a restore leaves the daemon with another (D-SEED-216).
func TestRestoreBringsTheCertificateBack(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(t *testing.T, in *opsInstall, served tls.Certificate)
	}{
		{"same host", func(*testing.T, *opsInstall, tls.Certificate) {}},
		{"another pair in place", func(t *testing.T, in *opsInstall, served tls.Certificate) {
			require.NoError(t, os.RemoveAll(filepath.Dir(in.certFile)))
			require.NotEqual(t, served.Certificate, in.certificateAtStart().Certificate)
		}},
		{"rebuilt host", func(t *testing.T, in *opsInstall, _ tls.Certificate) {
			require.NoError(t, os.RemoveAll(filepath.Dir(in.certFile)))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in, _ := backedUp(t, nil)
			served := in.certificateAtStart()
			archive := filepath.Join(t.TempDir(), "with-pair.tar.gz")
			code, _, stderr := in.run("backup", "-o", archive)
			require.Zero(t, code, stderr)
			tc.change(t, in, served)

			code, _, stderr = in.run("restore", "--yes", archive)
			require.Zero(t, code, stderr)

			restored := in.certificateAtStart()
			assert.Equal(t, served.Certificate, restored.Certificate, "the whole chain, not the server's alone")
			assert.Equal(t, served.PrivateKey, restored.PrivateKey)
		})
	}
}
