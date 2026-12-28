package main

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/runas"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/paths"
)

// resetFlags holds the parsed flags for the reset command.
type resetFlags struct {
	preserveAuth bool
	backup       bool
	force        bool
}

func initResetCmd(state *cliState) {
	resetCmd := &cobra.Command{
		Use:   "reset-config",
		Short: "Reset configuration to defaults",
		Long: `Reset configuration to defaults.

By default, this will create a backup of the current config and replace it
with a fresh default configuration. Authentication credentials can optionally
be preserved.`,
		Example: `  # Reset config with a confirmation prompt (creates a backup)
  seed reset-config

  # Reset but keep the existing admin user and password
  seed reset-config --preserve-auth

  # Reset without confirmation or backup (DANGEROUS)
  seed reset-config --force --backup=false`,
		PreRunE: func(_ *cobra.Command, _ []string) error {
			return guardConfigCommand(state, insteadOfResetConfig)
		},
		Run: func(cmd *cobra.Command, args []string) {
			runReset(cmd, args, state)
		},
	}
	resetCmd.Flags().Bool("preserve-auth", false, "Preserve authentication credentials")
	resetCmd.Flags().Bool("backup", true, "Create backup before reset")
	resetCmd.Flags().BoolP("force", "f", false, "Skip confirmation prompt")
	state.rootCmd.AddCommand(resetCmd)
}

// parseResetFlags extracts and validates all reset command flags.
func parseResetFlags(cmd *cobra.Command) (resetFlags, error) {
	var flags resetFlags
	var err error

	flags.preserveAuth, err = cmd.Flags().GetBool("preserve-auth")
	if err != nil {
		return flags, fmt.Errorf("getting preserve-auth flag: %w", err)
	}
	flags.backup, err = cmd.Flags().GetBool("backup")
	if err != nil {
		return flags, fmt.Errorf("getting backup flag: %w", err)
	}
	flags.force, err = cmd.Flags().GetBool("force")
	if err != nil {
		return flags, fmt.Errorf("getting force flag: %w", err)
	}
	return flags, nil
}

// confirmReset prompts the user for confirmation before resetting.
// Returns true if the user confirms, false otherwise.
func confirmReset(configPath string, preserveAuth bool) bool {
	fmt.Fprintf(os.Stdout, "This will reset the configuration at:\n  %s\n\n", configPath)
	if preserveAuth {
		fmt.Fprintln(os.Stdout, "Authentication credentials WILL be preserved.")
	} else {
		fmt.Fprintln(os.Stdout, "WARNING: Authentication credentials will be LOST!")
		fmt.Fprintln(os.Stdout, "Use --preserve-auth to keep your username and password.")
	}
	fmt.Fprint(os.Stdout, "\nContinue? [y/N]: ")

	reader := bufio.NewReader(os.Stdin)
	response, readErr := reader.ReadString('\n')
	if readErr != nil {
		fmt.Fprintf(os.Stderr, "Error reading input: %v\n", readErr)
		os.Exit(1)
	}
	response = strings.TrimSpace(strings.ToLower(response))
	return response == "y" || response == "yes"
}

// createConfigBackup creates a backup of the existing configuration.
func createConfigBackup(configPath string) {
	const maxBackups = 10
	backupMgr := config.NewBackupManager(configPath, "", maxBackups)
	backupInfo, backupErr := backupMgr.CreateBackup()
	if backupErr != nil {
		fmt.Fprintf(os.Stderr, "Warning: Failed to create backup: %v\n", backupErr)
	} else {
		fmt.Fprintf(os.Stdout, "Backup created: %s\n", backupInfo.Path)
	}
}

// preserveExistingCredentials copies credentials from existing config to new config.
func preserveExistingCredentials(newCfg, existingCfg *config.Config, flags resetFlags) {
	if existingCfg == nil {
		return
	}
	if flags.preserveAuth {
		newCfg.Auth.DefaultUsername = existingCfg.Auth.DefaultUsername
		newCfg.Auth.DefaultPasswordHash = existingCfg.Auth.DefaultPasswordHash
	}
}

// configToReset loads the present configuration, if there is one, and reports whether
// this version cannot use its file. That is an error when the account in it is to be kept.
func configToReset(configPath string, preserveAuth bool) (*config.Config, bool, error) {
	if _, err := os.Stat(configPath); errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	cfg, err := config.LoadForCommand(configPath)
	if config.Unusable(err) && !preserveAuth {
		return nil, true, nil
	}
	return cfg, false, err
}

func saveNewConfig(cfg *config.Config, configPath string) error {
	if err := os.MkdirAll(filepath.Dir(configPath), privateDirMode); err != nil {
		return err
	}
	return cfg.Save(configPath)
}

func runReset(cmd *cobra.Command, _ []string, state *cliState) {
	flags, err := parseResetFlags(cmd)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	configPath := paths.ResolveConfigPath(state.cfgFile, paths.ModeAuto)
	if err = runas.OwnerOf(lockDir(configPath)); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	existingCfg, unusable, loadErr := configToReset(configPath, flags.preserveAuth)
	if loadErr != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", loadErr)
		os.Exit(1)
	}

	// Confirm unless --force
	if !flags.force && !confirmReset(configPath, flags.preserveAuth) {
		fmt.Fprintln(os.Stdout, "Aborted.")
		return
	}

	// Create backup
	if flags.backup && existingCfg != nil {
		createConfigBackup(configPath)
	}

	if unusable {
		aside, asideErr := config.SetAside(configPath)
		if asideErr != nil {
			fmt.Fprintf(os.Stderr, "Error: could not keep the present configuration: %v\n", asideErr)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stdout, "This version cannot use the present configuration. It was kept as %s\n", aside)
	}

	// Create new default config and preserve credentials if requested
	newCfg := config.DefaultConfig()
	preserveExistingCredentials(newCfg, existingCfg, flags)

	if saveErr := saveNewConfig(newCfg, configPath); saveErr != nil {
		fmt.Fprintf(os.Stderr, "Error saving config: %v\n", saveErr)
		os.Exit(1)
	}

	fmt.Fprintf(os.Stdout, "Configuration reset to defaults at: %s\n", configPath)
	if !flags.preserveAuth {
		fmt.Fprintln(
			os.Stdout,
			"\nNOTE: You will need to re-run the setup wizard to set your password.",
		)
		fmt.Fprintln(os.Stdout, "Start the server and visit the web UI to complete setup.")
	}
}
