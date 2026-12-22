package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/paths"
)

const redactedValue = "[REDACTED]"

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
	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading config: %v\n", err)
		os.Exit(1)
	}

	// Redact secrets unless --no-redact
	if !noRedact {
		cfg = redactSecrets(cfg)
	}

	// Marshal to JSON
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error marshaling config: %v\n", err)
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
	return writeArchive(output, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

func redactSecrets(cfg *config.Config) *config.Config {
	// Make a shallow copy of the struct (excluding fields with mutexes)
	redacted := config.Config{
		Version:          cfg.Version,
		Server:           cfg.Server,
		Interface:        cfg.Interface,
		VLAN:             cfg.VLAN,
		IP:               cfg.IP,
		Discovery:        cfg.Discovery,
		NetworkDiscovery: cfg.NetworkDiscovery,
		DNS:              cfg.DNS,
		HealthChecks:     cfg.HealthChecks,
		Speedtest:        cfg.Speedtest,
		Iperf:            cfg.Iperf,
		Thresholds:       cfg.Thresholds,
		Auth:             cfg.Auth,
		Security:         cfg.Security,
		DHCP:             cfg.DHCP,
		SNMP:             cfg.SNMP,
		FABOptions:       cfg.FABOptions,
		DisplayOptions:   cfg.DisplayOptions,
		Logging:          cfg.Logging,
	}

	// Redact auth secrets
	redacted.Auth.DefaultPasswordHash = redactedValue

	// Redact vulnerability scanning API key
	redacted.Security.VulnerabilityScanning.NVDAPIKey = redactedValue

	return &redacted
}
