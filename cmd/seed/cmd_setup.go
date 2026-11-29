package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/foundation/pkg/instance"
	fndpw "github.com/MustardSeedNetworks/foundation/pkg/password"
	"github.com/MustardSeedNetworks/foundation/pkg/setupcode"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/paths"
)

// errAlreadySetUp refuses headless setup on a claimed install. Setup is for
// an unclaimed daemon only; a forgotten password goes through recovery, which
// also clears the second factors, so this command is never a side door.
var errAlreadySetUp = errors.New("seed is already set up; to reset a forgotten admin password " +
	"use password recovery from the login page")

func initSetupCmd(state *cliState) {
	setupCmd := &cobra.Command{
		Use:   "setup",
		Short: "Set the admin password without the web wizard",
		Long: `Claim an unclaimed install from the shell, for headless and scripted installs.

Exactly one of --generate-password (print a random password once) or
--password-stdin (read the first line of standard input) is required. The
password must pass the same policy as the web wizard. The command refuses an
install that is already set up; use password recovery for a forgotten
password. Run it while seed serve is stopped.`,
		Example: `  # Generate a strong password and print it once
  seed setup --generate-password

  # Generate a password and emit machine-readable output
  seed setup --generate-password --json

  # Set a password from a secrets manager
  vault read -field=password secret/seed | seed setup --password-stdin`,
		PreRunE: func(_ *cobra.Command, _ []string) error {
			return guardConfigCommand(state, insteadOfSetup)
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runSetup(cmd, state)
		},
	}
	setupCmd.Flags().Bool("generate-password", false, "Generate a random password and print it once")
	setupCmd.Flags().Bool("password-stdin", false, "Read the password from the first line of standard input")
	setupCmd.Flags().Bool("json", false, "Output the result as JSON")
	setupCmd.MarkFlagsMutuallyExclusive("generate-password", "password-stdin")
	setupCmd.MarkFlagsOneRequired("generate-password", "password-stdin")
	state.rootCmd.AddCommand(setupCmd)
}

// setupCredentials holds the result for output.
//
// The Password field is intentionally included in JSON output: it is set only
// by `seed setup --generate-password`, which shows the generated password to
// the operator once. Only its hash is persisted; this struct is never written
// to disk or sent over a network.
type setupCredentials struct {
	Username string `json:"username"`
	Password string `json:"password,omitempty"`
	Config   string `json:"config_path"`
}

// ensureConfigDir creates the config directory if needed.
func ensureConfigDir(configPath string) error {
	dir := filepath.Dir(configPath)
	if dir == "" || dir == "." {
		return nil
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("creating config directory: %w", err)
	}
	return nil
}

// outputCredentials writes the result to stdout in the requested format.
func outputCredentials(creds setupCredentials, asJSON bool) error {
	if asJSON {
		//nolint:gosec // G117: bootstrap-only output to operator on first-run setup; Password is intentionally shown once and never persisted in this form
		data, err := json.MarshalIndent(creds, "", "  ")
		if err != nil {
			return fmt.Errorf("marshaling credentials: %w", err)
		}
		fmt.Fprintln(os.Stdout, string(data))
		return nil
	}
	if creds.Password == "" {
		fmt.Fprintf(os.Stdout, "Admin password set for %s (config %s).\n", creds.Username, creds.Config)
		return nil
	}
	fmt.Fprintln(os.Stdout, "╔══════════════════════════════════════════════════════════════════╗")
	fmt.Fprintln(os.Stdout, "║                   SEED - CREDENTIALS GENERATED                   ║")
	fmt.Fprintln(os.Stdout, "╠══════════════════════════════════════════════════════════════════╣")
	fmt.Fprintf(os.Stdout, "║  Username: %-53s ║\n", creds.Username)
	fmt.Fprintf(os.Stdout, "║  Password: %-53s ║\n", creds.Password)
	fmt.Fprintln(os.Stdout, "║                                                                  ║")
	fmt.Fprintln(os.Stdout, "║  IMPORTANT: Save this password securely!                         ║")
	fmt.Fprintln(os.Stdout, "║  It will not be shown again.                                     ║")
	fmt.Fprintln(os.Stdout, "╚══════════════════════════════════════════════════════════════════╝")
	return nil
}

func runSetup(cmd *cobra.Command, state *cliState) error {
	generate, err := cmd.Flags().GetBool("generate-password")
	if err != nil {
		return err
	}
	asJSON, err := cmd.Flags().GetBool("json")
	if err != nil {
		return err
	}
	configPath := paths.ResolveConfigPath(state.cfgFile, paths.ModeAuto)
	creds, err := setupHeadless(cmd.Context(), configPath, generate, cmd.InOrStdin())
	if err != nil {
		if errors.Is(err, errAlreadySetUp) {
			return withExitCode(exitRefused, err)
		}
		return err
	}
	return outputCredentials(creds, asJSON)
}

// setupHeadless claims an unclaimed install: the instance lock is held for the
// whole write, so a daemon cannot start underneath it; the password passes the
// shared policy; the user store gets the admin (or, after a config reset over a
// kept database, the existing admin is reset with its factors cleared); and
// only then is the config hash written, the write that marks the install
// claimed.
func setupHeadless(ctx context.Context, configPath string, generate bool, stdin io.Reader) (setupCredentials, error) {
	lock, err := instance.Acquire(lockDir(configPath))
	if err != nil {
		if held, ok := errors.AsType[*instance.HeldError](err); ok {
			return setupCredentials{}, withExitCode(exitRefused, held)
		}
		return setupCredentials{}, fmt.Errorf("take the single-instance lock: %w", err)
	}
	defer func() { _ = lock.Release() }()

	cfg, err := config.Load(configPath)
	if err != nil {
		return setupCredentials{}, fmt.Errorf("loading config: %w", err)
	}
	if !auth.IsDefaultPasswordHash(cfg.Auth.DefaultPasswordHash) {
		return setupCredentials{}, errAlreadySetUp
	}

	creds := setupCredentials{Username: cfg.Auth.DefaultUsername, Config: configPath}
	password, err := readSetupPassword(generate, stdin)
	if err != nil {
		return setupCredentials{}, err
	}
	if _, err = auth.CheckPassword(ctx, password, []string{creds.Username}); err != nil {
		return setupCredentials{}, fmt.Errorf("password refused: %w", err)
	}
	hash, err := fndpw.Hash(password)
	if err != nil {
		return setupCredentials{}, fmt.Errorf("hashing password: %w", err)
	}
	if err = storeSetupAdmin(ctx, databasePath(cfg), creds.Username, hash); err != nil {
		return setupCredentials{}, err
	}

	cfg.Auth.DefaultPasswordHash = hash
	if cfg.Auth.JWTSecret == "" {
		cfg.Auth.JWTSecret = auth.GenerateJWTSecret()
	}
	if err = ensureConfigDir(configPath); err != nil {
		return setupCredentials{}, err
	}
	if err = cfg.Save(configPath); err != nil {
		return setupCredentials{}, fmt.Errorf("saving config: %w", err)
	}
	if generate {
		creds.Password = password
	}
	return creds, nil
}

func readSetupPassword(generate bool, stdin io.Reader) (string, error) {
	if generate {
		return setupcode.GeneratePassword()
	}
	return setupcode.ReadPassword(stdin)
}

// storeSetupAdmin writes the admin to the user store the daemon will open:
// create it, or reset an existing admin's password and clear its factors and
// sessions in one transaction.
func storeSetupAdmin(ctx context.Context, dbPath, username, hash string) error {
	db, err := database.Open(dbPath)
	if err != nil {
		return fmt.Errorf("opening database %s: %w", dbPath, err)
	}
	defer func() { _ = db.Close() }()

	_, err = db.CreateUser(ctx, username, hash, roles.Admin)
	if errors.Is(err, users.ErrUserExists) {
		err = db.ResetCredentials(ctx, username, hash)
	}
	if err != nil {
		return fmt.Errorf("storing admin %s: %w", username, err)
	}
	return nil
}

// databasePath is the SQLite file seed serve opens for cfg.
func databasePath(cfg *config.Config) string {
	if cfg.Database.Path != "" {
		return cfg.Database.Path
	}
	return filepath.FromSlash(paths.DefaultDatabaseFile)
}
