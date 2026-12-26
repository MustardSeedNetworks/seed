package main

import (
	"fmt"
	"io"
	"os"
	"runtime"

	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/roots/pkg/winservice"

	"github.com/MustardSeedNetworks/seed/internal/version"
)

// binaryName is the canonical name of the seed binary used in cobra Use:,
// systemd unit, installer paths, and Linux user/group references.
const binaryName = "seed"

// cliState holds the CLI configuration state and commands.
type cliState struct {
	cfgFile        string
	trustedProxies string
	certDir        string
	// interfacePolicyFile is --interface-policy-file: an approvals file this
	// daemon owns, for a daemon run by hand (D-SEED-128).
	interfacePolicyFile string
	// dataDir is --data-dir: a data directory this daemon owns (seed#4258).
	dataDir       string
	rootCmd       *cobra.Command
	completionCmd *cobra.Command
}

// Execute adds all child commands to the root command and sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
// All CLI state is created here to satisfy gochecknoglobals - no package-level vars.
func Execute() {
	os.Exit(runCLI(os.Args[1:], os.Stdout, os.Stderr))
}

// runCLI runs the command tree against args and returns the process exit
// status. It is Execute without the [os.Exit], so the exit codes the operations
// commands promise can be tested.
func runCLI(args []string, stdout, stderr io.Writer) int {
	state := newCLIState()
	initCommands(state)
	showExamplesFor(runtime.GOOS, state.rootCmd)
	state.rootCmd.SetArgs(args)
	state.rootCmd.SetOut(stdout)
	state.rootCmd.SetErr(stderr)
	if err := state.rootCmd.Execute(); err != nil {
		if msg := err.Error(); msg != "" {
			fmt.Fprintln(stderr, msg)
		}
		return exitCodeFor(err)
	}
	return 0
}

// newCLIState creates a new CLI state with all commands configured.
func newCLIState() *cliState {
	state := &cliState{}

	// Note: Run function is set in initCommands() to avoid initialization cycle
	state.rootCmd = &cobra.Command{
		Use: binaryName,
		// runCLI prints the error once, and the operations commands report
		// their own failures with an exit status rather than a usage dump.
		SilenceErrors: true,
		Short:         "Seed - Network Diagnostics by Mustard Seed Networks",
		Long: fmt.Sprintf(`Seed %s - Network Diagnostics by Mustard Seed Networks

A comprehensive network diagnostic tool that provides:`, version.GetVersion()) + `

  - Network device discovery and monitoring
  - WiFi troubleshooting (signal/SNR, neighbor scan, channel utilization)
  - Speed testing and performance analysis
  - DHCP rogue detection
  - Vulnerability scanning
  - Cable diagnostics
  - VLAN management
  - Real-time network monitoring

Seed runs as a web server with a modern React-based UI.`,
		Example: `  # Start the web server (also: ` + "`seed serve`" + `)
  seed

  # Use a specific config file
  seed --config /etc/seed/seed.json

  # See per-command help
  seed help install`,
	}

	state.completionCmd = &cobra.Command{
		Use:   "completion [bash|zsh|fish|powershell]",
		Short: "Generate shell completion script",
		Long: `To load completions:

Bash:
  $ source <(seed completion bash)

  # To load completions for each session, execute once:
  # Linux:
  $ seed completion bash > /etc/bash_completion.d/seed
  # macOS:
  $ seed completion bash > $(brew --prefix)/etc/bash_completion.d/seed

Zsh:
  # If shell completion is not already enabled in your environment,
  # you will need to enable it.  You can execute the following once:
  $ echo "autoload -U compinit; compinit" >> ~/.zshrc

  # To load completions for each session, execute once:
  $ seed completion zsh > "${fpath[1]}/_seed"

  # You will need to start a new shell for this setup to take effect.

Fish:
  $ seed completion fish | source

  # To load completions for each session, execute once:
  $ seed completion fish > ~/.config/fish/completions/seed.fish

PowerShell:
  PS> seed completion powershell | Out-String | Invoke-Expression

  # To load completions for every new session, run:
  PS> seed completion powershell > seed.ps1
  # and source this file from your PowerShell profile.
`,
		DisableFlagsInUseLine: true,
		ValidArgs:             []string{"bash", "zsh", "fish", "powershell"},
		Args:                  cobra.MatchAll(cobra.ExactArgs(1), cobra.OnlyValidArgs),
		Run: func(cmd *cobra.Command, args []string) {
			var err error
			switch args[0] {
			case "bash":
				err = cmd.Root().GenBashCompletion(os.Stdout)
			case "zsh":
				err = cmd.Root().GenZshCompletion(os.Stdout)
			case "fish":
				err = cmd.Root().GenFishCompletion(os.Stdout, true)
			case "powershell":
				err = cmd.Root().GenPowerShellCompletionWithDesc(os.Stdout)
			}
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error generating completion: %v\n", err)
				os.Exit(1)
			}
		},
	}

	return state
}

// initCommands initializes all subcommands and their flags.
// This replaces init() functions to satisfy gochecknoinits linter.
func initCommands(state *cliState) {
	// Set version for --version flag and help output
	state.rootCmd.Version = version.GetVersion()

	// Set the Run function here to avoid initialization cycle with cfgFile
	state.rootCmd.Run = func(cmd *cobra.Command, args []string) {
		serve(cmd, args, state)
	}

	state.rootCmd.PersistentPreRunE = func(cmd *cobra.Command, _ []string) error {
		return followService(cmd, state, winservice.InstalledEnvironment)
	}

	// Persistent flags are available to all subcommands
	state.rootCmd.PersistentFlags().
		StringVar(&state.cfgFile, "config", "", "config file path (default: XDG config paths or configs/seed.json)")
	state.rootCmd.PersistentFlags().
		StringVar(&state.trustedProxies, "trusted-proxies", "", "comma-separated list of trusted proxy IPs/CIDRs for X-Forwarded-For")

	// The daemon's certificate and data directories. Local to the commands that
	// serve: install-ca must keep finding the installed service's certificate,
	// and `seed setup` the service's setup code.
	state.rootCmd.Flags().StringVar(&state.certDir, "cert-dir", "", certDirUsage)
	state.rootCmd.Flags().StringVar(&state.dataDir, "data-dir", "", dataDirUsage)
	state.rootCmd.Flags().StringVar(&state.interfacePolicyFile, "interface-policy-file", "", interfacePolicyFileUsage)

	// Add completion command
	state.rootCmd.AddCommand(state.completionCmd)

	// Initialize all subcommands
	initCredentialsCmd(state)
	initExportCmd(state)
	initInstallCmd(state)
	initInstallCACmd(state)
	initInterfaceCmd(state)
	initLicenseCmd(state)
	initPlatformCmd(state)
	initBackupCmd(state)
	initLogsCmd(state)
	initOpenCmd(state)
	initResetCmd(state)
	initResetDatabaseCmd(state)
	initCompactDatabaseCmd(state)
	initRestoreCmd(state)
	initServeCmd(state)
	initServiceCmd(state)
	initSetupCmd(state)
	initStatusCmd(state)
	initSupportBundleCmd(state)
	initTokenCmd(state)
	initUninstallCmd(state)
	initUpdateCmd(state)
	initValidateCmd(state)
	initVersionCmd(state)
}
