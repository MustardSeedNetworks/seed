// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/winservice"

	"github.com/MustardSeedNetworks/seed/internal/paths"
)

// What internal/paths and internal/config read of a service's own settings.
const (
	configPathEnv = "SEED_CONFIG_PATH"
	httpsPortEnv  = "SEED_HTTPS_PORT"
	certFileEnv   = "SEED_TLS_CERT_FILE"
	keyFileEnv    = "SEED_TLS_KEY_FILE"
)

// followService makes a command read the configuration file that the installed
// Windows service was given for itself, and the port and certificate that it was given
// in place of the ones in there. Windows tells them to no other process. A caller who
// names a file gets that one. installed is winservice.InstalledEnvironment.
func followService(cmd *cobra.Command, state *cliState, installed func(string) ([]string, error)) error {
	name := topCommand(cmd)
	if !readsTheServicesConfig(name) || state.cfgFile != "" || os.Getenv(configPathEnv) != "" {
		return nil
	}
	env, err := installed(paths.WindowsServiceName)
	if err == nil {
		return adoptSettings(name, env)
	}
	if securedir.OutOfSight(err) {
		return nil // whoever may not see the service's settings has a Seed of their own
	}
	err = fmt.Errorf("find the configuration file of the installed service: %w", err)
	switch name {
	case "support-bundle": // it helps to put the service right
		_, err = fmt.Fprintf(cmd.ErrOrStderr(), "Warning: %v\n", err)
		return err
	case "status":
		return withExitCode(exitStatusUnknown, err)
	default:
		return withExitCode(exitFailure, err)
	}
}

func adoptSettings(command string, env []string) error {
	names := []string{configPathEnv}
	if !savesTheConfig(command) {
		if os.Getenv(httpsPortEnv) == "" {
			names = append(names, httpsPortEnv)
		}
		if os.Getenv(certFileEnv) == "" && os.Getenv(keyFileEnv) == "" { // never one from each
			names = append(names, certFileEnv, keyFileEnv)
		}
	}
	for _, name := range names {
		if value := winservice.Setting(env, name); value != "" {
			if err := os.Setenv(name, value); err != nil {
				return err
			}
		}
	}
	return nil
}

// savesTheConfig names the commands that write the configuration they loaded, and so
// would write the service's own settings into a file.
func savesTheConfig(command string) bool {
	return command == "setup" || command == "reset-config" || command == "export-config"
}

// topCommand is the name of the command that cmd is or belongs to.
func topCommand(cmd *cobra.Command) string {
	for cmd.HasParent() && cmd.Parent().HasParent() {
		cmd = cmd.Parent()
	}
	return cmd.Name()
}

// readsTheServicesConfig leaves out the daemon, which has its settings already, and an
// update, which asks for them on its own: it writes down why it could not read them.
// install-ca asks on its own, too, and only when it has to know the certificate.
func readsTheServicesConfig(command string) bool {
	switch command {
	case "backup", "compact-database", "credentials", "export-config", "logs", "reset-config",
		"reset-database", "restore", "setup", "status", "support-bundle", "token", "validate-config":
		return true
	default:
		return false
	}
}
