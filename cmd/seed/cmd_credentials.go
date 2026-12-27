package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/roots/pkg/recovery"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/paths"
)

func initCredentialsCmd(state *cliState) {
	credentialsCmd := &cobra.Command{
		Use:   "credentials",
		Short: "Check setup status",
		Long: `Check if initial setup is required and display setup instructions.

This command reads the config the installed service uses and reports
whether the admin account has been created, and the config it read. It
writes nothing. If setup is required, it says how to reach the web setup
wizard, which creates the admin account and its password.

Use the --json flag to output the status in machine-readable JSON format.`,
		Example: `  # Show setup status as a banner
  seed credentials

  # Machine-readable output
  seed credentials --json`,
		PreRunE: func(_ *cobra.Command, _ []string) error {
			return guardConfigCommand(state, insteadOfCredentials)
		},
		Run: func(cmd *cobra.Command, args []string) {
			runCredentials(cmd, args, state)
		},
	}
	credentialsCmd.Flags().Bool("json", false, "output status as JSON")
	state.rootCmd.AddCommand(credentialsCmd)
}

// credentialsStatus is what `seed credentials` reports.
type credentialsStatus struct {
	NeedsSetup bool   `json:"needs_setup"`
	Username   string `json:"username"`
	Config     string `json:"config_path"`
	URL        string `json:"url"`
	// RecoveryTrigger is the file to create when the admin password is lost.
	RecoveryTrigger string `json:"recovery_trigger,omitempty"`
	Message         string `json:"message"`
}

// readCredentialsStatus reads the config at configPath without writing
// anything: a status command must not create a config or its directory.
// dataDir is the daemon's, under which recovery watches for its trigger.
func readCredentialsStatus(configPath, dataDir string) (credentialsStatus, error) {
	cfg, err := config.LoadForCommand(configPath)
	if err != nil {
		return credentialsStatus{}, fmt.Errorf("load %s: %w", configPath, err)
	}
	status := credentialsStatus{
		NeedsSetup: auth.IsDefaultPasswordHash(cfg.Auth.DefaultPasswordHash),
		Username:   cfg.Auth.DefaultUsername,
		Config:     configPath,
		URL:        fmt.Sprintf("https://localhost:%d", cfg.Server.Port),
	}
	if status.NeedsSetup {
		status.Message = "Initial setup required. Open the web UI to create the admin account, " +
			"or run `seed setup` while the service is stopped."
	} else {
		status.RecoveryTrigger = filepath.Join(dataDir, "recovery", recovery.TriggerName)
		status.Message = "Setup complete. If the admin password is lost, create " + status.RecoveryTrigger +
			"; the sign-in page then asks for the token Seed writes beside it."
	}
	return status, nil
}

func runCredentials(cmd *cobra.Command, _ []string, state *cliState) {
	status, err := readCredentialsStatus(
		paths.ResolveConfigPath(state.cfgFile, paths.ModeAuto), paths.Resolve(paths.ModeAuto).DataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if outputJSON, _ := cmd.Flags().GetBool("json"); outputJSON {
		jsonData, marshalErr := json.MarshalIndent(status, "", "  ")
		if marshalErr != nil {
			fmt.Fprintf(os.Stderr, "Error: Failed to marshal status: %v\n", marshalErr)
			os.Exit(1)
		}
		fmt.Fprintln(os.Stdout, string(jsonData))
		return
	}
	printCredentialsBanner(status)
}

func printCredentialsBanner(status credentialsStatus) {
	fmt.Fprintln(os.Stdout, "╔══════════════════════════════════════════════════════════════════╗")
	fmt.Fprintln(os.Stdout, "║                       SEED - SETUP STATUS                        ║")
	fmt.Fprintln(os.Stdout, "║              Mustard Seed Networks                               ║")
	fmt.Fprintln(os.Stdout, "╠══════════════════════════════════════════════════════════════════╣")
	if status.NeedsSetup {
		fmt.Fprintln(os.Stdout, "║  Status: SETUP REQUIRED                                          ║")
		fmt.Fprintln(os.Stdout, "║                                                                  ║")
		fmt.Fprintln(os.Stdout, "║  Open your web browser and navigate to:                          ║")
		fmt.Fprintf(os.Stdout, "║    %-61s ║\n", status.URL)
		fmt.Fprintln(os.Stdout, "║                                                                  ║")
		fmt.Fprintln(os.Stdout, "║  The setup wizard asks for the setup code it wrote on this host, ║")
		fmt.Fprintln(os.Stdout, "║  then creates the admin account. Headless: seed setup.           ║")
	} else {
		fmt.Fprintln(os.Stdout, "║  Status: SETUP COMPLETE                                          ║")
		fmt.Fprintln(os.Stdout, "║                                                                  ║")
		fmt.Fprintf(os.Stdout, "║  Username: %-53s ║\n", status.Username)
		fmt.Fprintln(os.Stdout, "║                                                                  ║")
		fmt.Fprintln(os.Stdout, "║  Change the password in the web UI. If it is lost, create this   ║")
		fmt.Fprintln(os.Stdout, "║  file; the sign-in page then asks for the token Seed writes:     ║")
		fmt.Fprintf(os.Stdout, "║    %-61s ║\n", status.RecoveryTrigger)
	}
	fmt.Fprintln(os.Stdout, "║                                                                  ║")
	fmt.Fprintf(os.Stdout, "║  Config: %-55s ║\n", status.Config)
	fmt.Fprintln(os.Stdout, "╚══════════════════════════════════════════════════════════════════╝")
}
