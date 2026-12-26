package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/paths"
)

func initValidateCmd(state *cliState) {
	validateCmd := &cobra.Command{
		Use:     "validate-config",
		PreRunE: func(_ *cobra.Command, _ []string) error { return guardConfigRead(state) },
		Short:   "Validate configuration file",
		Long:    "Validate the configuration file against the schema without starting the server",
		Example: `  # Validate the active config (uses XDG/--config resolution)
  seed validate-config

  # Validate a specific config file
  seed validate-config --config /etc/seed/seed.json

  # Machine-readable output
  seed validate-config --json`,
		Run: func(cmd *cobra.Command, args []string) {
			runValidate(cmd, args, state)
		},
	}
	validateCmd.Flags().Bool("json", false, "Output results as JSON")
	state.rootCmd.AddCommand(validateCmd)
}

// ValidationResult holds the validation output.
type ValidationResult struct {
	Valid  bool     `json:"valid"`
	Errors []string `json:"errors,omitempty"`
	Path   string   `json:"path"`
}

func runValidate(cmd *cobra.Command, _ []string, state *cliState) {
	outputAsJSON, err := cmd.Flags().GetBool("json")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting json flag: %v\n", err)
		os.Exit(1)
	}

	// Resolve config path using paths package
	configPath := paths.ResolveConfigPath(state.cfgFile, paths.ModeAuto)

	result := ValidationResult{
		Valid: true,
		Path:  configPath,
	}

	// Check file exists
	if _, statErr := os.Stat(configPath); os.IsNotExist(statErr) {
		result.Valid = false
		result.Errors = append(result.Errors, fmt.Sprintf("config file not found: %s", configPath))
		outputResult(result, outputAsJSON)
		os.Exit(1)
	}

	// Load config
	cfg, loadErr := config.Load(configPath)
	if loadErr != nil {
		result.Valid = false
		result.Errors = append(result.Errors, fmt.Sprintf("failed to parse config: %v", loadErr))
		outputResult(result, outputAsJSON)
		os.Exit(1)
	}

	// Run validation
	if validateErr := cfg.Validate(); validateErr != nil {
		result.Valid = false
		result.Errors = append(result.Errors, validateErr.Error())
	}

	outputResult(result, outputAsJSON)

	if !result.Valid {
		os.Exit(1)
	}
}

func outputResult(result ValidationResult, asJSON bool) {
	if asJSON {
		data, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error marshaling result: %v\n", err)
			return
		}
		fmt.Fprintln(os.Stdout, string(data))
		return
	}

	// Human-readable output
	fmt.Fprintf(os.Stdout, "Config: %s\n", result.Path)
	if result.Valid {
		fmt.Fprintln(os.Stdout, "Status: VALID")
	} else {
		fmt.Fprintln(os.Stdout, "Status: INVALID")
	}

	for _, e := range result.Errors {
		fmt.Fprintf(os.Stdout, "  ERROR: %s\n", e)
	}
}
