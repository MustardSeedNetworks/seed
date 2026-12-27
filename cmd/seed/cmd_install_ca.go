package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"runtime"

	"github.com/MustardSeedNetworks/roots/pkg/truststore"
	"github.com/MustardSeedNetworks/roots/pkg/winservice"
	"github.com/spf13/cobra"

	api "github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/paths"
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
certificate for the computer you browse from. It needs no administrator and
works for a remote browser. install-ca is for this host's own system store, which curl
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

If the service serves a certificate of your own (server.cert_file in its
configuration, or SEED_TLS_CERT_FILE), --print-fingerprint prints the fingerprint
of that one, and install-ca trusts nothing. On Linux and macOS, set
SEED_TLS_CERT_FILE and SEED_TLS_KEY_FILE for this command too if the service has
them. Reading the service's configuration can need an administrator.

Supported platforms (each needs an administrator):
  macOS    System Keychain
  Linux    System CA bundle via update-ca-certificates / update-ca-trust
  Windows  LocalMachine\Root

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
  sudo seed install-ca --cert server.crt`,
		Run: func(cmd *cobra.Command, _ []string) {
			runInstallCA(cmd.Context(), state, flags)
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
	case windowsOS:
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

// runInstallCA is the cobra Run callback for install-ca. The errors
// already say what failed, why and the next step, so they print unchanged.
func runInstallCA(ctx context.Context, state *cliState, flags truststore.Flags) {
	if err := installCA(ctx, os.Stdout, state, flags, winservice.InstalledEnvironment); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

// installCA runs the action flags name. Uninstall takes out what was recorded and
// --cert names its file, so neither asks which certificate the service serves.
func installCA(
	ctx context.Context, w io.Writer, state *cliState, flags truststore.Flags,
	installed func(string) ([]string, error),
) error {
	if flags.Cert == "" && !flags.Uninstall {
		served, err := operatorsCertificate(state, installed)
		switch {
		case err != nil:
			return cannotTellCertificate(err)
		case served != "" && !flags.PrintFingerprint:
			return notOurCertificate(served)
		}
		flags.Cert = served
	}
	return installCACLI().Exec(ctx, w, flags)
}

// operatorsCertificate is the certificate of the operator's own that the installed
// service serves, or empty when it serves the one Seed generates.
func operatorsCertificate(state *cliState, installed func(string) ([]string, error)) (string, error) {
	if state.cfgFile == "" && os.Getenv(configPathEnv) == "" {
		env, err := installed(paths.WindowsServiceName)
		if err != nil {
			return "", fmt.Errorf("read the settings of the installed service: %w", err)
		}
		if err = adoptSettings(installCACommandName, env); err != nil {
			return "", err
		}
	}
	configPath := paths.ResolveConfigPath(state.cfgFile, paths.ModeSystem)
	cfg, err := config.LoadForCommand(configPath)
	if err != nil {
		return "", fmt.Errorf("load config %s: %w", configPath, err)
	}
	if cfg.Server.CertFile == "" && cfg.Server.KeyFile == "" {
		return "", nil
	}
	if cfg.Server.CertFile == "" || cfg.Server.KeyFile == "" { // Seed does not start with that
		return "", errors.New("server.cert_file and server.key_file must be configured together")
	}
	system := paths.Resolve(paths.ModeSystem)
	return layoutFor(cfg, configPath, firstSet(system.Root, system.DataDir)).CertFile, nil
}

func cannotTellCertificate(err error) error {
	next := "correct that"
	if errors.Is(err, fs.ErrPermission) {
		next = "run the command as root (sudo)"
		if runtime.GOOS == "windows" {
			next = "run the command in an elevated prompt (Run as administrator)"
		}
	}
	return &truststore.Error{
		What: "nothing was done, because install-ca cannot tell which certificate Seed serves",
		Why:  err.Error(),
		Next: next + ", or name the certificate with --cert",
		Err:  err,
	}
}

// notOurCertificate refuses to trust or replace the certificate that Seed generates
// while the service serves the operator's own.
func notOurCertificate(served string) error {
	return &truststore.Error{
		What: "nothing was changed",
		Why: "Seed serves " + served + ", which you supplied (server.cert_file or " + certFileEnv + "), and " +
			"install-ca trusts and replaces only the certificate that Seed generates",
		Next: "trust the authority that issued yours; to use Seed's own certificate instead, clear " +
			"server.cert_file and server.key_file, or unset " + certFileEnv + " and " + keyFileEnv + " for the service",
	}
}
