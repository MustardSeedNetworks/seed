package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/roots/pkg/instance"
	fndpw "github.com/MustardSeedNetworks/roots/pkg/password"
	"github.com/MustardSeedNetworks/roots/pkg/passwordpolicy"
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"
	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/identity/mfa"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/paths"
)

const headlessPassphrase = "quokka lantern orbit marmalade thistle"

// headlessInstall writes an install for setupHeadless: a config with the
// given hash whose database lives beside it.
func headlessInstall(t *testing.T, hash string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	configPath := filepath.Join(dir, "seed.json")
	dbPath := filepath.Join(dir, "seed.db")
	cfg := config.DefaultConfig()
	cfg.Auth.DefaultUsername = "admin"
	cfg.Auth.DefaultPasswordHash = hash
	cfg.Database.Path = dbPath
	if err := cfg.Save(configPath); err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	return configPath, dbPath
}

func TestSetupHeadless(t *testing.T) {
	claimed, err := fndpw.Hash("an existing operator passphrase here")
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := fndpw.Hash("seed")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		hash     string
		generate bool
		stdin    string
		wantErr  error
	}{
		{name: "generated password", hash: auth.SetupModePlaceholder, generate: true},
		{name: "password from stdin", hash: "", stdin: headlessPassphrase + "\n"},
		{
			name:    "weak stdin password is refused",
			hash:    "",
			stdin:   "Password1234!\n",
			wantErr: passwordpolicy.ErrTooWeak,
		},
		{name: "empty stdin is refused", hash: "", stdin: "", wantErr: nil},
		{name: "claimed install is refused", hash: claimed, generate: true, wantErr: errAlreadySetUp},
		{name: "old default password counts as unclaimed", hash: legacy, generate: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			configPath, dbPath := headlessInstall(t, tt.hash)
			creds, setupErr := setupHeadless(
				t.Context(),
				layout{ConfigPath: configPath, DBPath: dbPath},
				"admin",
				tt.generate,
				setupcode.UpdatesOn,
				strings.NewReader(tt.stdin),
			)
			cfg, loadErr := config.Load(configPath)
			if loadErr != nil {
				t.Fatal(loadErr)
			}
			if tt.wantErr != nil || (!tt.generate && tt.stdin == "") {
				assertSetupRefused(t, setupErr, tt.wantErr, cfg.Auth.DefaultPasswordHash, tt.hash)
				return
			}
			if setupErr != nil {
				t.Fatalf("setupHeadless: %v", setupErr)
			}
			password := strings.TrimSuffix(tt.stdin, "\n")
			if tt.generate {
				password = creds.Password
			} else if creds.Password != "" {
				t.Error("a stdin password was echoed back")
			}
			assertAdminPassword(t, cfg.Auth.DefaultPasswordHash, dbPath, password)
		})
	}
}

func TestSetupHeadlessRemovesTheCodeADaemonLeft(t *testing.T) {
	configPath, dbPath := headlessInstall(t, auth.SetupModePlaceholder)
	// The service keeps its database one folder below the setup code.
	codeDir := api.SetupCodeDir(t.TempDir())
	codes, err := setupcode.New(codeDir, setupcode.DefaultTTL, setupcode.Options{Trust: paths.ProcessTrust(codeDir)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = codes.Issue(); err != nil {
		t.Fatal(err)
	}

	l := layout{ConfigPath: configPath, DBPath: dbPath, SetupCodeDir: codeDir}
	if _, err = setupHeadless(t.Context(), l, "admin", true, setupcode.UpdatesOn, os.Stdin); err != nil {
		t.Fatalf("setupHeadless: %v", err)
	}
	if _, err = os.Stat(codeDir); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the setup code is still in %s: %v", codeDir, err)
	}
}

// The code of the service is no business of a setup for another config.
func TestLayoutNamesTheSetupCodeOfItsOwnInstallOnly(t *testing.T) {
	installed := paths.Resolve(paths.ModeAuto)
	for config, want := range map[string]string{
		installed.ConfigFile:                       api.SetupCodeDir(installed.DataDir),
		filepath.Join(t.TempDir(), "another.json"): "",
	} {
		cmd := &cobra.Command{}
		addWorkDirFlag(cmd)
		// Not resolveLayout: this machine's own config may not be readable here.
		l, err := findInstall(&cliState{cfgFile: config}, cmd)
		if err != nil {
			t.Fatal(err)
		}
		if l.SetupCodeDir != want {
			t.Errorf("config %s: setup code in %q, want %q", config, l.SetupCodeDir, want)
		}
	}
}

func assertSetupRefused(t *testing.T, err, want error, gotHash, wantHash string) {
	t.Helper()
	if err == nil || (want != nil && !errors.Is(err, want)) {
		t.Fatalf("err = %v, want %v", err, want)
	}
	if gotHash != wantHash {
		t.Error("a refused setup changed the config hash")
	}
}

func assertAdminPassword(t *testing.T, configHash, dbPath, password string) {
	t.Helper()
	if ok, _ := fndpw.Verify(configHash, password); !ok {
		t.Error("config hash does not verify the password")
	}
	assertStoredAdmin(t, dbPath, "admin", password)
}

func assertStoredAdmin(t *testing.T, dbPath, username, password string) {
	t.Helper()
	db, err := database.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	admin, err := db.GetUser(t.Context(), username)
	if err != nil {
		t.Fatalf("%s not in the user store: %v", username, err)
	}
	if ok, _ := fndpw.Verify(admin.PasswordHash, password); !ok || admin.Role != roles.Admin || !admin.IsActive {
		t.Errorf("stored %s does not verify or is not an active admin: %+v", username, admin)
	}
}

// After a config reset over a kept database, headless setup resets the
// existing admin: new password, no TOTP, no passkeys.
func TestSetupHeadlessResetsAnExistingAdmin(t *testing.T) {
	configPath, dbPath := headlessInstall(t, "")
	db, err := database.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	admin, err := db.CreateUser(ctx, "admin", "old-hash", roles.Admin)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.EnrolTOTP(ctx, "admin", "JBSWY3DPEHPK3PXP"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.AddWebAuthnCredential(ctx, admin.ID,
		mfa.WebAuthnCredential{CredentialID: []byte("old"), Record: []byte("{}")}); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	if _, err = setupHeadless(
		ctx,
		layout{ConfigPath: configPath, DBPath: dbPath},
		"admin",
		false,
		setupcode.UpdatesOn,
		strings.NewReader(headlessPassphrase),
	); err != nil {
		t.Fatalf("setupHeadless: %v", err)
	}

	db, err = database.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if secret, _, _ := db.GetTOTP(ctx, "admin"); secret != "" {
		t.Error("TOTP survived headless setup")
	}
	if creds, _ := db.ListWebAuthnCredentials(ctx, admin.ID); len(creds) != 0 {
		t.Errorf("passkeys survived headless setup: %d", len(creds))
	}
}

// The instance lock is held for the write, so setup refuses while a daemon
// (or another setup) holds it.
func TestSetupHeadlessRefusesWhileLocked(t *testing.T) {
	configPath, dbPath := headlessInstall(t, "")
	lock, err := instance.Acquire(filepath.Dir(configPath))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lock.Release() })

	_, err = setupHeadless(t.Context(), layout{ConfigPath: configPath, DBPath: dbPath}, "admin", true,
		setupcode.UpdatesOn, os.Stdin)
	if _, held := errors.AsType[*instance.HeldError](err); !held || exitCodeFor(err) != exitRefused {
		t.Fatalf("err = %v (exit %d), want a refused HeldError", err, exitCodeFor(err))
	}
}

// With no database yet, headless setup writes only the config and leaves the
// database for the daemon to create; it never creates one itself.
func TestSetupHeadlessLeavesAMissingDatabaseToTheDaemon(t *testing.T) {
	configPath, _ := headlessInstall(t, "")
	missing := filepath.Join(t.TempDir(), "not-yet.db")
	if _, err := setupHeadless(
		t.Context(),
		layout{ConfigPath: configPath, DBPath: missing},
		"admin",
		true,
		setupcode.UpdatesOn,
		os.Stdin,
	); err != nil {
		t.Fatalf("setupHeadless: %v", err)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Errorf("setup created the database: %v", err)
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if auth.IsDefaultPasswordHash(cfg.Auth.DefaultPasswordHash) {
		t.Error("config still unclaimed")
	}
}

// --username names the admin: the config records it with the hash and the
// user store holds it as an admin, even where a viewer had that name. A
// refused name changes nothing.
func TestSetupHeadlessUsername(t *testing.T) {
	tests := []struct {
		name     string
		username string
		ok       bool
	}{
		{"chosen name", "netops", true},
		{"existing viewer's name", "kris", true},
		{"one character", "x", true},
		{"email style", "ops@example.com", true},
		{"empty", "", false},
		{"space", "net ops", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			configPath, dbPath := headlessInstallWithViewer(t, "kris")
			creds, err := setupHeadless(t.Context(), layout{ConfigPath: configPath, DBPath: dbPath}, tt.username, false,
				setupcode.UpdatesOn, strings.NewReader(headlessPassphrase))
			cfg, loadErr := config.Load(configPath)
			if loadErr != nil {
				t.Fatal(loadErr)
			}
			if !tt.ok {
				assertHeadlessUnchanged(t, err, cfg)
				return
			}
			if err != nil {
				t.Fatalf("setupHeadless: %v", err)
			}
			if creds.Username != tt.username || cfg.Auth.DefaultUsername != tt.username {
				t.Errorf("username = %q, config %q; want %q", creds.Username, cfg.Auth.DefaultUsername, tt.username)
			}
			assertStoredAdmin(t, dbPath, tt.username, headlessPassphrase)
		})
	}
}

// headlessInstallWithViewer is an unclaimed install over a kept database that
// holds a viewer named viewer.
func headlessInstallWithViewer(t *testing.T, viewer string) (string, string) {
	t.Helper()
	configPath, dbPath := headlessInstall(t, "")
	db, err := database.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err = db.CreateUser(t.Context(), viewer, "old-hash", roles.Viewer); err != nil {
		t.Fatal(err)
	}
	return configPath, dbPath
}

func assertHeadlessUnchanged(t *testing.T, err error, cfg *config.Config) {
	t.Helper()
	if err == nil || cfg.Auth.DefaultUsername != "admin" || !auth.IsDefaultPasswordHash(cfg.Auth.DefaultPasswordHash) {
		t.Fatalf("err = %v, config %q; want a refusal that changes nothing", err, cfg.Auth.DefaultUsername)
	}
}

// The wizard's update choice is saved beside the database by headless setup:
// on is the default check mode, off is off.
func TestSetupHeadlessSavesTheUpdateChoice(t *testing.T) {
	tests := []struct {
		name     string
		updates  setupcode.Updates
		wantMode update.Mode
	}{
		{name: "on is check", updates: setupcode.UpdatesOn, wantMode: update.ModeCheck},
		{name: "off is off", updates: setupcode.UpdatesOff, wantMode: update.ModeOff},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			configPath, dbPath := headlessInstall(t, "")
			if _, err := setupHeadless(t.Context(), layout{ConfigPath: configPath, DBPath: dbPath}, "admin", false,
				tt.updates, strings.NewReader(headlessPassphrase)); err != nil {
				t.Fatalf("setupHeadless: %v", err)
			}
			got, err := update.LoadSettings(filepath.Dir(dbPath))
			if err != nil || got.Mode != tt.wantMode {
				t.Fatalf("saved %+v (%v), want mode %q", got, err, tt.wantMode)
			}
		})
	}
}

// An update choice that is neither on nor off is refused before anything is
// written: no admin in the user store, no claim in the config.
func TestSetupHeadlessRefusesAnInvalidUpdateChoice(t *testing.T) {
	for _, updates := range []setupcode.Updates{"maybe", "", "ON"} {
		t.Run(string(updates), func(t *testing.T) {
			configPath, dbPath := headlessInstall(t, "")
			_, err := setupHeadless(t.Context(), layout{ConfigPath: configPath, DBPath: dbPath}, "admin", false,
				updates, strings.NewReader(headlessPassphrase))
			if !errors.Is(err, setupcode.ErrUpdates) {
				t.Fatalf("err = %v, want %v", err, setupcode.ErrUpdates)
			}
			cfg, loadErr := config.Load(configPath)
			if loadErr != nil {
				t.Fatal(loadErr)
			}
			if !auth.IsDefaultPasswordHash(cfg.Auth.DefaultPasswordHash) {
				t.Error("a refused update choice still claimed the install")
			}
			db, openErr := database.Open(dbPath)
			if openErr != nil {
				t.Fatal(openErr)
			}
			defer func() { _ = db.Close() }()
			if _, getErr := db.GetUser(t.Context(), "admin"); getErr == nil {
				t.Error("a refused update choice still left an admin in the user store")
			}
		})
	}
}
