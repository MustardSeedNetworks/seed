package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/paths"
	"github.com/MustardSeedNetworks/seed/internal/support"
)

func initExportCmd(state *cliState) {
	exportCmd := &cobra.Command{
		Use:     "export-config",
		PreRunE: func(_ *cobra.Command, _ []string) error { return guardConfigRead(state) },
		Short:   "Export configuration",
		Long:    "Export configuration as JSON with secrets redacted (safe for sharing)",
		Example: `  # Print redacted config to stdout
  seed export-config

  # Save redacted config to a file
  seed export-config -o seed-config.json

  # Export with secrets included (DANGEROUS — never share this output)
  seed export-config --no-redact -o seed-config-full.json`,
		Run: func(cmd *cobra.Command, args []string) {
			runExport(cmd, args, state)
		},
	}
	exportCmd.Flags().StringP("output", "o", "-", "Output file (- for stdout)")
	exportCmd.Flags().Bool("no-redact", false, "Do not redact secrets (DANGEROUS)")
	state.rootCmd.AddCommand(exportCmd)
}

func runExport(cmd *cobra.Command, _ []string, state *cliState) {
	output, err := cmd.Flags().GetString("output")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting output flag: %v\n", err)
		os.Exit(1)
	}
	noRedact, err := cmd.Flags().GetBool("no-redact")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting no-redact flag: %v\n", err)
		os.Exit(1)
	}

	// Resolve config path
	configPath := paths.ResolveConfigPath(state.cfgFile, paths.ModeAuto)

	// Load config
	cfg, err := config.LoadForCommand(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading config: %v\n", err)
		os.Exit(1)
	}

	data, err := cfg.Marshal()
	if err == nil && !noRedact {
		data, err = redactSecrets(data)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error exporting config: %v\n", err)
		os.Exit(1)
	}

	// Write output
	if output == "-" {
		fmt.Fprintln(os.Stdout, string(data))
	} else {
		if err = writeExport(output, data, noRedact); err != nil {
			fmt.Fprintf(os.Stderr, "Error writing file: %v\n", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "Config exported to: %s\n", output)
	}
}

// writeExport writes the exported config to output. One that keeps its secrets
// goes to a new file only the operator and the system's administrators can
// open; a redacted one may replace an earlier export.
func writeExport(output string, data []byte, secrets bool) error {
	if !secrets {
		return os.WriteFile(output, data, 0o600)
	}
	file, err := createOperatorFile(output, "")
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	return file.finish(err)
}

// redactSecrets removes every credential by the support bundle's rules, which
// work on the names in the document, so a new setting is covered without a
// change here.
func redactSecrets(document []byte) ([]byte, error) {
	redacted, _, err := support.RedactJSON(document)
	return redacted, err
}
