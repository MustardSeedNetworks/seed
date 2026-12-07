package main

import (
	"context"
	"crypto/x509"
	"fmt"
	"io"
	"os"
	"runtime"

	"github.com/MustardSeedNetworks/foundation/pkg/httpserver"
	"github.com/MustardSeedNetworks/foundation/pkg/truststore"
	"github.com/spf13/cobra"

	api "github.com/MustardSeedNetworks/seed/internal/api"
)

// installCACommandName is the cobra subcommand name, shared by registration
// and the hints that name the command.
const installCACommandName = "install-ca"

// installCAFlags holds the parsed command-line flags for install-ca.
type installCAFlags struct {
	certPath         string
	uninstall        bool
	printFingerprint bool
}

func initInstallCACmd(state *cliState) {
	installCACmd := &cobra.Command{
		Use:   installCACommandName,
		Short: "Install seed's self-signed root certificate into the OS trust store",
		Long: `Install seed's self-signed root certificate into the operating
system's trust store so browsers stop showing the "not secure" warning when
visiting the seed UI over HTTPS.

The certificate seed generates on first start is a single-tier self-signed
root: it is both the leaf served on the TLS handshake and its own issuer.
Installing it as a trusted root tells the OS to accept it for SSL.

install-ca finds the certificate the installed service uses, whatever
directory you run it from:
  Linux    /var/lib/seed/certs/server.crt
  macOS    /usr/local/seed/certs/server.crt
  Windows  %ProgramData%\Seed\certs\server.crt
It never trusts a certificate from the working directory. Pass --cert to
trust a different file.

Supported platforms:
  macOS    System Keychain (requires sudo)
  Linux    System CA bundle via update-ca-certificates / update-ca-trust
  Windows  LocalMachine\Root (requires elevated shell)

Verification:
  seed install-ca --print-fingerprint
  curl -sk https://localhost:8443/__version | jq -r .tlsFingerprint
The two values must match.`,
		Example: `  # Install seed's self-signed root into the OS trust store
  sudo seed install-ca

  # Print the cert's SHA-256 fingerprint (no trust-store change)
  seed install-ca --print-fingerprint

  # Remove the previously installed root from the OS trust store
  sudo seed install-ca --uninstall

  # Install a non-default certificate file
  sudo seed install-ca --cert /etc/seed/certs/server.crt`,
		Run: func(cmd *cobra.Command, args []string) {
			runInstallCA(cmd, args, state)
		},
	}
	installCACmd.Flags().String("cert", "",
		"Path to the PEM-encoded certificate to install (default: the installed service's certificate)")
	installCACmd.Flags().Bool("uninstall", false,
		"Remove seed's certificate from the OS trust store")
	installCACmd.Flags().Bool("print-fingerprint", false,
		"Print the SHA-256 fingerprint of the certificate and exit without modifying the trust store")
	state.rootCmd.AddCommand(installCACmd)
}

// parseInstallCAFlags extracts the install-ca command flags.
func parseInstallCAFlags(cmd *cobra.Command) (installCAFlags, error) {
	var flags installCAFlags
	var err error
	flags.certPath, err = cmd.Flags().GetString("cert")
	if err != nil {
		return flags, fmt.Errorf("getting cert flag: %w", err)
	}
	flags.uninstall, err = cmd.Flags().GetBool("uninstall")
	if err != nil {
		return flags, fmt.Errorf("getting uninstall flag: %w", err)
	}
	flags.printFingerprint, err = cmd.Flags().GetBool("print-fingerprint")
	if err != nil {
		return flags, fmt.Errorf("getting print-fingerprint flag: %w", err)
	}
	return flags, nil
}

// caOptions is seed's policy for foundation's install-ca: the shared
// certificate locator, exactly the certificate the listener generates (so
// install-ca trusts nothing else), the command that makes the service
// generate it, and the port the verification command names.
func caOptions(certFile string) truststore.CAOptions {
	return truststore.CAOptions{
		Product:   "seed",
		Locator:   certLocator(certFile),
		StartHint: serviceStartHint(runtime.GOOS),
		Port:      defaultHTTPSPort,
		Cert:      api.SelfSignedCertOptions(),
	}
}

// trustRecord is where install-ca remembers the certificate it trusted: a
// root-only directory, never beside the certificate, so uninstall removes
// what was trusted even after the daemon has replaced its pair.
func trustRecord() truststore.Record {
	return truststore.Record{Dir: truststore.RecordDir(serviceDirNames())}
}

// installAndRecord trusts the located certificate and records it. A record
// that cannot be written does not undo the trust; it is reported, and
// uninstall then falls back to the certificate the daemon serves.
func installAndRecord(ctx context.Context, w, errOut io.Writer, opts truststore.CAOptions) error {
	loc, err := opts.Locator.Find()
	if err != nil {
		// InstallCA words the same failure with its next step.
		return truststore.InstallCA(ctx, w, opts)
	}
	pem, readErr := os.ReadFile(loc.CertPath)
	if err = truststore.InstallCA(ctx, w, opts); err != nil {
		return err
	}
	if readErr == nil {
		readErr = trustRecord().Write(pem)
	}
	if readErr != nil {
		fmt.Fprintf(
			errOut,
			"Warning: the certificate is trusted, but seed could not record it for uninstall (%v).\n",
			readErr,
		)
	}
	return nil
}

// uninstallRecorded removes the certificate install-ca recorded, which is the
// one the trust store holds even if the daemon has since replaced its pair.
// The record is accepted only if it is exactly seed's certificate for this
// host; without a record (a trust from before records existed) it removes the
// certificate the daemon serves. Each removal is an exact SHA-256 match.
func uninstallRecorded(ctx context.Context, w io.Writer, opts truststore.CAOptions) error {
	record := trustRecord()
	pem, _, found, err := record.Read(func(cert *x509.Certificate) error {
		return httpserver.CheckTrustAnchor(cert, opts.Cert)
	})
	if err != nil {
		return err
	}
	if !found {
		return truststore.UninstallCA(ctx, w, opts)
	}
	tmp, err := os.CreateTemp("", "seed-trusted-*.crt")
	if err != nil {
		return fmt.Errorf("stage the recorded certificate: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.Write(pem)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("stage the recorded certificate: %w", err)
	}
	recorded := opts
	recorded.Locator = httpserver.Locator{CertFile: tmp.Name()}
	if err = truststore.UninstallCA(ctx, w, recorded); err != nil {
		return err
	}
	return record.Remove()
}

// defaultHTTPSPort is the port the verification command names; the daemon
// listens there unless server.port says otherwise.
const defaultHTTPSPort = 8443

// serviceStartHint is how an operator starts the installed service on goos.
func serviceStartHint(goos string) string {
	switch goos {
	case "darwin":
		return "the service (`sudo launchctl kickstart system/com.seed`)"
	case "windows":
		return "the service (`Start-Service SeedNetworkDiagnostics`)"
	default:
		return "the service (`sudo systemctl start seed`)"
	}
}

// runInstallCA is the cobra Run callback for install-ca. foundation's errors
// already say what failed, why and the next step, so they print unchanged.
func runInstallCA(cmd *cobra.Command, _ []string, _ *cliState) {
	flags, err := parseInstallCAFlags(cmd)
	if err == nil {
		opts := caOptions(flags.certPath)
		switch {
		case flags.printFingerprint:
			err = truststore.PrintFingerprint(os.Stdout, opts)
		case flags.uninstall:
			err = uninstallRecorded(context.Background(), os.Stdout, opts)
		default:
			err = installAndRecord(context.Background(), os.Stdout, os.Stderr, opts)
		}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
