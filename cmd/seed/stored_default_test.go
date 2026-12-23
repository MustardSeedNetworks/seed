// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"database/sql"
	"strings"
	"testing"

	fndpw "github.com/MustardSeedNetworks/roots/pkg/password"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
)

// databaseWithLegacyDefault is a database whose admin still has the old
// default password.
func databaseWithLegacyDefault(t *testing.T) string {
	t.Helper()
	path := dbtest.Path(t)
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	hash, err := fndpw.Hash("seed")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.CreateUser(t.Context(), "admin", hash, roles.Admin); err != nil {
		t.Fatal(err)
	}
	return path
}

// refuseUserWrites makes every update of the users table fail.
func refuseUserWrites(t *testing.T, path string) {
	t.Helper()
	conn, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if _, err = conn.ExecContext(t.Context(), `CREATE TRIGGER refuse_user_writes BEFORE UPDATE ON users
		BEGIN SELECT RAISE(ABORT, 'injected write failure'); END`); err != nil {
		t.Fatal(err)
	}
}

func TestStartRetiresAStoredLegacyDefault(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Database.Path = databaseWithLegacyDefault(t)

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
	user, err := db.GetUser(t.Context(), "admin")
	if err != nil {
		t.Fatal(err)
	}
	if user.PasswordHash != auth.SetupModePlaceholder {
		t.Error("the old default password is still stored")
	}
}

// A check that cannot finish stops the start, with the status the service
// manager does not retry on.
func TestStartRefusesWhenALegacyDefaultCannotBeRetired(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Database.Path = databaseWithLegacyDefault(t)
	refuseUserWrites(t, cfg.Database.Path)

	persist, err := initializeDatabase(cfg, nil)
	if err == nil {
		_ = persist.Close()
		t.Fatal("Seed would start with the old default password still stored")
	}
	if got := exitCodeFor(err); got != exitNeedsOperator {
		t.Errorf("exit status = %d, want %d", got, exitNeedsOperator)
	}
	for _, want := range []string{cfg.Database.Path, "injected write failure", "start Seed again"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not contain %q: %v", want, err)
		}
	}
}
