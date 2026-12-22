package database_test

import (
	"context"
	"database/sql"
	"testing"

	fndpw "github.com/MustardSeedNetworks/roots/pkg/password"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
)

const unsavedPassword = "quokka lantern orbit marmalade thistle"

// lockFixture is a manager over a real database whose user writes a test can
// make fail.
type lockFixture struct {
	db      *database.DB
	manager *auth.Manager
	side    *sql.DB
}

func newLockFixture(t *testing.T) lockFixture {
	t.Helper()
	path := dbtest.Path(t)
	db, err := database.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	hash, err := fndpw.Hash(unsavedPassword)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.CreateUser(t.Context(), "admin", hash, roles.Admin); err != nil {
		t.Fatal(err)
	}
	side, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = side.Close() })
	m := auth.NewManager("admin", "")
	m.SetUserStore(database.NewUserStoreAdapter(db))
	return lockFixture{db: db, manager: m, side: side}
}

func (f lockFixture) exec(t *testing.T, statement string) {
	t.Helper()
	if _, err := f.side.ExecContext(t.Context(), statement); err != nil {
		t.Fatal(err)
	}
}

func (f lockFixture) breakWrites(t *testing.T) {
	t.Helper()
	f.exec(t, `CREATE TRIGGER refuse_user_writes BEFORE UPDATE ON users
		BEGIN SELECT RAISE(ABORT, 'injected write failure'); END`)
}

func (f lockFixture) repairWrites(t *testing.T) {
	t.Helper()
	f.exec(t, `DROP TRIGGER refuse_user_writes`)
}

func (f lockFixture) guessWrong(t *testing.T, times int) {
	t.Helper()
	for range times {
		if err := f.manager.VerifyPasswordOnly(t.Context(), "admin", "wrong"); err == nil {
			t.Fatal("a wrong password was accepted")
		}
	}
}

func (f lockFixture) signsIn(t *testing.T) bool {
	t.Helper()
	return f.manager.VerifyPasswordOnly(t.Context(), "admin", unsavedPassword) == nil
}

// Five wrong passwords lock the account whether or not they can be saved, and
// saved and unsaved ones count together.
func TestFailedSignInsLockTheAccountWhenTheyCannotBeSaved(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                       string
		saved, unsaved, savedAfter int
		wantSignIn                 bool
	}{
		{"four unsaved leave it open", 0, 4, 0, true},
		{"five unsaved", 0, 5, 0, false},
		{"three saved, then two unsaved", 3, 2, 0, false},
		{"four unsaved, then one saved", 0, 4, 1, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newLockFixture(t)
			f.guessWrong(t, tt.saved)
			f.breakWrites(t)
			f.guessWrong(t, tt.unsaved)
			if tt.savedAfter > 0 {
				f.repairWrites(t)
				f.guessWrong(t, tt.savedAfter)
			}
			if got := f.signsIn(t); got != tt.wantSignIn {
				t.Errorf("the right password signs in = %v, want %v", got, tt.wantSignIn)
			}
		})
	}
}

// Whatever clears the saved lock clears the unsaved one: recovery must let a
// locked-out operator back in at once.
func TestUnsavedLockIsClearedWithTheSavedOne(t *testing.T) {
	t.Parallel()
	hash, err := fndpw.Hash(unsavedPassword)
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string]func(context.Context, *database.DB) error{
		"credential reset": func(ctx context.Context, db *database.DB) error {
			return db.ResetCredentials(ctx, "admin", hash)
		},
		"password recovery": func(ctx context.Context, db *database.DB) error {
			return db.RecoverUserPassword(ctx, "admin", hash)
		},
		"completed sign-in": func(ctx context.Context, db *database.DB) error {
			return db.RecordLoginSuccess(ctx, "admin")
		},
	}
	for name, unlock := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newLockFixture(t)
			f.breakWrites(t)
			f.guessWrong(t, 5)
			f.repairWrites(t)
			if unlockErr := unlock(t.Context(), f.db); unlockErr != nil {
				t.Fatal(unlockErr)
			}
			if !f.signsIn(t) {
				t.Error("the account is still locked")
			}
		})
	}
}
