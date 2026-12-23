package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"runtime"

	"github.com/MustardSeedNetworks/roots/pkg/truststore"
	"github.com/spf13/cobra"

	api "github.com/MustardSeedNetworks/seed/internal/api"
)

// installCACommandName is the cobra subcommand name, shared by registration
// and the hints that name the command.
const installCACommandName = "install-ca"

func initInstallCACmd(state *cliState) {
	var flags truststore.Flags
	installCACmd := &cobra.Command{
		Use:   installCACommandName,
		Short: "Trust seed's certificate in the OS trust store",
		Long: `Install the certificate that vouches for seed into the operating
system's trust store so browsers stop showing the "not secure" warning when
visiting the seed UI over HTTPS.

For a browser, the web UI is simpler: "Trust Seed's certificate" under the
sign-in form, or Settings > General > Trust this certificate, downloads the
certificate for the computer you browse from, with no sudo, and works for a
remote browser. install-ca is for this host's own system store, which curl
and other command-line clients on it read.

On first start seed generates two certificates: the one it serves, and the
authority that signed it. install-ca trusts the authority, which can only
vouch for this host's own names, and its private key was discarded once it had
signed.

To replace both, run install-ca --new-certificate, restart the service, and run
install-ca again, which also ends this host's trust in the old authority. The
service keeps its private key. Every other computer goes on trusting the old
authority until you remove it there, and has to trust the new one.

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
		Example: `  # Trust seed's certificate on this host
  sudo seed install-ca

  # Print the cert's SHA-256 fingerprint (no trust-store change)
  seed install-ca --print-fingerprint

  # Remove the trust again
  sudo seed install-ca --uninstall

  # Install a non-default certificate file
  sudo seed install-ca --cert /etc/seed/certs/server.crt`,
		Run: func(cmd *cobra.Command, _ []string) {
			runInstallCA(cmd.Context(), flags)
		},
	}
	// roots owns the flags and the choice of action; cobra parses them.
	goFlags := flag.NewFlagSet(installCACommandName, flag.ContinueOnError)
	flags.Register(goFlags)
	installCACmd.Flags().AddGoFlagSet(goFlags)
	state.rootCmd.AddCommand(installCACmd)
}

// caOptions is seed's policy for roots' install-ca: the shared
// certificate locator, exactly the certificate the listener generates (so
// install-ca trusts nothing else), the record of what it trusted (so
// uninstall removes only that), the command that makes the service generate
// it, and the port the verification command names.
func caOptions(certFile string) truststore.CAOptions {
	return truststore.CAOptions{
		Product:   "seed",
		Locator:   certLocator(certFile),
		StartHint: serviceStartHint(runtime.GOOS),
		Port:      defaultHTTPSPort,
		Cert:      api.SelfSignedCertOptions(),
		Record:    trustRecord(),
	}
}

// trustRecord is where install-ca remembers the certificate it trusted: a
// root-only directory, never beside the certificate, so uninstall removes
// what was trusted even after the daemon has replaced its pair.
func trustRecord() truststore.Record {
	return truststore.Record{Dir: truststore.RecordDir(serviceDirNames())}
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

// installCACLI is seed's policy for roots' install-ca runner.
func installCACLI() truststore.CLI {
	return truststore.CLI{
		Program: "seed",
		Options: func(certFile string) (truststore.CAOptions, error) {
			return caOptions(certFile), nil
		},
	}
}

// runInstallCA is the cobra Run callback for install-ca. roots' errors
// already say what failed, why and the next step, so they print unchanged.
func runInstallCA(ctx context.Context, flags truststore.Flags) {
	if err := installCACLI().Exec(ctx, os.Stdout, flags); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
