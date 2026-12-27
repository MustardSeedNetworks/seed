// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"crypto/tls"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/support"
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
			code, stdout, stderr := in.run("backup", "-o", archive)
			require.Zero(t, code, stderr)
			assert.Contains(t, stdout, "The archive holds the TLS private key, so keep it safe.")
			tc.change(t, in, served)

			code, _, stderr = in.run("restore", "--yes", archive)
			require.Zero(t, code, stderr)

			restored := in.certificateAtStart()
			assert.Equal(t, served.Certificate, restored.Certificate, "the whole chain, not the server's alone")
			assert.Equal(t, served.PrivateKey, restored.PrivateKey)
		})
	}
}

// TestBackupLeavesOutHalfATLSPair: a restore refuses half a pair, so a backup
// must not write one, the copy a restore makes of the current state included.
func TestBackupLeavesOutHalfATLSPair(t *testing.T) {
	in, whole := backedUp(t, nil)
	in.certificateAtStart()
	require.NoError(t, os.Remove(in.keyFile))
	in.writeFile(in.keyringPath(), "keyring")

	archive := filepath.Join(t.TempDir(), "half.tar.gz")
	code, stdout, stderr := in.run("backup", "-o", archive)
	require.Zero(t, code, stderr)
	assert.Contains(t, stdout, "The TLS certificate and key are not in it, because "+in.keyFile+" is missing.")
	assert.Contains(t, stdout, "The archive holds the credential keyring, so keep it safe.")
	assert.NotContains(t, readTarGz(t, archive), support.EntryCertificate)

	for _, backup := range []string{archive, whole} {
		code, _, stderr = in.run("restore", "--yes", backup)
		require.Zero(t, code, stderr)
	}
}

// atEnd runs then when the file has been read to its end, once armed.
type atEnd struct {
	io.ReadSeeker

	rewound int
	then    func()
}

func (r *atEnd) Seek(offset int64, whence int) (int64, error) {
	r.rewound++
	return r.ReadSeeker.Seek(offset, whence)
}

func (r *atEnd) Read(p []byte) (int, error) {
	n, err := r.ReadSeeker.Read(p)
	if errors.Is(err, io.EOF) && r.rewound > 0 && r.then != nil {
		r.then()
		r.then = nil
	}
	return n, err
}

// TestAFailedRestoreNamesTheCopyItLeaves: the copy of the current state is
// written before the first change, so it exists when that change fails, and it
// holds the TLS key.
func TestAFailedRestoreNamesTheCopyItLeaves(t *testing.T) {
	in, _ := backedUp(t, nil)
	served := in.certificateAtStart()
	archive := filepath.Join(t.TempDir(), "with-pair.tar.gz")
	code, _, stderr := in.run("backup", "-o", archive)
	require.Zero(t, code, stderr)
	file, err := os.Open(archive)
	require.NoError(t, err)
	defer func() { _ = file.Close() }()
	l := layout{
		ConfigPath: in.configPath, WorkDir: in.workDir, DBPath: in.dbPath, CertFile: in.certFile, KeyFile: in.keyFile,
	}
	plan, err := planRestore(t.Context(), l, t.TempDir(), file, restorePathsUnset)
	require.NoError(t, err)
	defer plan.close()

	// The certificate goes to a new place, where something gets in the way
	// after the backup is staged and before it is installed.
	moved := filepath.Join(filepath.Dir(in.workDir), "moved", "server.crt")
	for i := range plan.targets {
		if plan.targets[i].Entry == support.EntryCertificate {
			plan.targets[i].Path = moved
		}
	}
	blocked := &atEnd{ReadSeeker: file, then: func() { require.NoError(t, os.Mkdir(moved, 0o700)) }}
	err = plan.install(archive, blocked, io.Discard)

	require.ErrorContains(t, err, "nothing was changed")
	copies, globErr := filepath.Glob(filepath.Join(restoreWorkDir(l, archive),
		strings.TrimSuffix(filepath.Base(archive), archiveSuffix)+".pre-restore-*"+archiveSuffix))
	require.NoError(t, globErr)
	require.Len(t, copies, 1)
	require.ErrorContains(t, err, copies[0])
	require.ErrorContains(t, err, "TLS private key")
	assert.Contains(t, readTarGz(t, copies[0]), support.EntryKey)
	assert.Equal(t, served.Certificate, in.certificateAtStart().Certificate)
}
