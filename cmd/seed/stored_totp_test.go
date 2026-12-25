// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
)

// configWithPlaintextTOTP is a config with a credential key, over a database
// whose admin has a TOTP secret that is not sealed.
func configWithPlaintextTOTP(t *testing.T) *config.Config {
	t.Helper()
	cfg := config.DefaultConfig()
	if err := cfg.InitCredentialKeyring(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	cfg.Database.Path = dbtest.Path(t)
	db, err := database.Open(cfg.Database.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err = db.CreateUser(t.Context(), "admin", "$argon2id$x", roles.Admin); err != nil {
		t.Fatal(err)
	}
	if err = db.EnrolTOTP(t.Context(), "admin", "JBSWY3DPEHPK3PXP"); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestStartErasesUnsealedTOTPSecrets(t *testing.T) {
	cfg := configWithPlaintextTOTP(t)
	persist, err := initializeDatabase(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = persist.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(cfg.Database.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	stored, enabled, err := db.GetTOTP(t.Context(), "admin")
	if err != nil {
		t.Fatal(err)
	}
	if !enabled || stored != "" {
		t.Errorf("enabled = %v, secret erased = %v; want both", enabled, stored == "")
	}
}

func TestStartRefusesWhenATOTPSecretCannotBeErased(t *testing.T) {
	cfg := configWithPlaintextTOTP(t)
	refuseUserWrites(t, cfg.Database.Path)

	persist, err := initializeDatabase(cfg, nil)
	if err == nil {
		_ = persist.Close()
		t.Fatal("Seed would start with a TOTP secret still in plaintext")
	}
	if got := exitCodeFor(err); got != exitNeedsOperator {
		t.Errorf("exit status = %d, want %d", got, exitNeedsOperator)
	}
	if !strings.Contains(err.Error(), "two-factor secrets") {
		t.Errorf("error does not say what failed: %v", err)
	}
}
