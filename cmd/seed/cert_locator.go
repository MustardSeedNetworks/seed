package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/httpserver"
)

// certDirUsage is the help text for the daemon's --cert-dir flag.
const certDirUsage = "directory holding this daemon's certificate and key, instead of the installed service's " +
	"(for a test or demo run; the directory must belong to the account running seed)"

// dataDirUsage is the help text for the daemon's --data-dir flag.
const dataDirUsage = "directory holding this daemon's setup code, captures and TFTP files, instead of the " +
	"installed service's (for a test or demo run; the directory must belong to the account running seed)"

// certLocator is the one answer to "where is seed's certificate". The daemon
// resolves its certificate directory from it and install-ca finds the file to
// trust with it, so the two cannot name different files. certFile is
// install-ca's --cert; the daemon passes "".
//
// The installed service's directory wins over the working directory, so a
// daemon run by hand on a host where the service is installed uses the
// service's root-owned certificate rather than minting a second one wherever
// it was started. There is no directory environment variable: sudo drops it,
// so install-ca would not see what the daemon saw. The daemon alone takes an
// explicit --cert-dir (Locator.Dir), which skips the installed directory; a
// run that names its own directory, such as the E2E suite, never touches the
// root-owned one.
func certLocator(certFile string) httpserver.Locator {
	return httpserver.Locator{
		CertFile: certFile,
		// The installed service's directory: the systemd and launchd working
		// directory on Unix, %ProgramData%\Seed (internal/paths) on Windows.
		Candidates: httpserver.ServiceCertDirs(serviceDirNames()),
		// The Linux package's account owns that directory (User= in
		// deploy/deb/seed.service).
		ServiceAccount: "seed",
	}
}

// serviceDirNames names the installed service's directory on each OS.
func serviceDirNames() httpserver.ServiceDirNames {
	return httpserver.ServiceDirNames{Darwin: "seed", Linux: "seed", Windows: "Seed"}
}

// daemonCertDir is the certificate directory the daemon serves from. It is
// loc.Resolve(), except that an installed service directory that exists is
// used even when Resolve skipped it (no certificate yet, or one this account
// cannot read). Owner decision 2026-11-30: a daemon run by hand on a host with
// the service installed uses the service's root-owned directory rather than
// quietly minting a second certificate wherever it was started, so an account
// that cannot read that directory gets an error naming it and the next step.
func daemonCertDir(loc httpserver.Locator, goos string) (string, error) {
	resolved := loc.Resolve()
	if resolved.Source != httpserver.SourceWorkingDir && resolved.Source != httpserver.SourceFirstRun {
		return resolved.Dir, nil
	}
	for _, dir := range loc.Candidates {
		_, err := os.Stat(filepath.Join(dir, httpserver.DefaultCertFileName))
		if errors.Is(err, fs.ErrPermission) {
			return "", apierr.Wrap(
				err,
				apierr.PermissionDenied,
				fmt.Sprintf(
					"The installed seed service keeps its certificate in %s, which this account cannot read.",
					dir,
				),
				"Run seed as the service ("+serviceStartHint(goos)+"), or run this command with sudo.",
			)
		}
		if _, dirErr := os.Stat(dir); dirErr == nil {
			return dir, nil
		}
	}
	return resolved.Dir, nil
}
