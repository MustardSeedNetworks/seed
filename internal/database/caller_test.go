package database_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/identity/mfa"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/tokens"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
)

// accessWrite is one write that changes who can use Seed.
type accessWrite struct {
	name    string
	prepare func(ctx context.Context, db *database.DB, target *users.User) error
	write   func(ctx context.Context, db *database.DB, target *users.User) error
}

func accessWrites() []accessWrite {
	const issuer, unusable = "https://idp.example.test/", "unusable"
	passkey := []byte("credential")
	return []accessWrite{
		{"create an account", nil, func(ctx context.Context, db *database.DB, _ *users.User) error {
			_, err := db.CreateUser(ctx, "new", "hash", roles.Admin)
			return err
		}},
		{"change a role", nil, func(ctx context.Context, db *database.DB, u *users.User) error {
			_, err := db.ChangeUser(ctx, u.Username, users.Change{Role: roles.Admin})
			return err
		}},
		{"delete an account", nil, func(ctx context.Context, db *database.DB, u *users.User) error {
			return db.DeleteUser(ctx, u.Username)
		}},
		{"set a password", nil, func(ctx context.Context, db *database.DB, u *users.User) error {
			return db.UpdateUserPassword(ctx, u.Username, "new-hash", false)
		}},
		{"link an identity", nil, func(ctx context.Context, db *database.DB, u *users.User) error {
			return db.LinkIdentity(ctx, u.Username, issuer, "subject")
		}},
		{"unlink an identity", nil, func(ctx context.Context, db *database.DB, u *users.User) error {
			return db.UnlinkIdentity(ctx, u.Username)
		}},
		{"turn TOTP on", nil, func(ctx context.Context, db *database.DB, u *users.User) error {
			return db.EnrolTOTP(ctx, u.Username, "secret")
		}},
		{"replace a TOTP secret", func(ctx context.Context, db *database.DB, u *users.User) error {
			return db.EnrolTOTP(ctx, u.Username, unusable)
		}, func(ctx context.Context, db *database.DB, u *users.User) error {
			return db.ReplaceTOTP(ctx, u.Username, unusable, "secret")
		}},
		{"turn TOTP off", nil, func(ctx context.Context, db *database.DB, u *users.User) error {
			return db.DisableTOTP(ctx, u.Username)
		}},
		{"add a passkey", nil, func(ctx context.Context, db *database.DB, u *users.User) error {
			_, err := db.AddWebAuthnCredential(
				ctx,
				u.ID,
				mfa.WebAuthnCredential{CredentialID: passkey, Record: []byte("{}")},
			)
			return err
		}},
		{"remove a passkey", func(ctx context.Context, db *database.DB, u *users.User) error {
			_, err := db.AddWebAuthnCredential(
				ctx,
				u.ID,
				mfa.WebAuthnCredential{CredentialID: passkey, Record: []byte("{}")},
			)
			return err
		}, func(ctx context.Context, db *database.DB, u *users.User) error {
			return db.DeleteWebAuthnCredential(ctx, u.ID, passkey)
		}},
		{"rename a passkey", func(ctx context.Context, db *database.DB, u *users.User) error {
			_, err := db.AddWebAuthnCredential(
				ctx,
				u.ID,
				mfa.WebAuthnCredential{CredentialID: passkey, Record: []byte("{}")},
			)
			return err
		}, func(ctx context.Context, db *database.DB, u *users.User) error {
			return db.RenameWebAuthnCredential(ctx, u.ID, passkey, "new name")
		}},
		{"revoke an API token", func(ctx context.Context, db *database.DB, u *users.User) error {
			return database.NewAPITokenRepository(db).Insert(ctx, tokens.Record{
				ID:            "token",
				OwnerUsername: u.Username,
				Name:          "ci",
				Scope:         roles.Admin,
				TokenHash:     "hash",
				Prefix:        "p",
				CreatedAt:     time.Now(),
			})
		}, func(ctx context.Context, db *database.DB, u *users.User) error {
			return database.NewAPITokenRepository(db).Revoke(ctx, "token", u.Username)
		}},
		{"store an API token", nil, func(ctx context.Context, db *database.DB, u *users.User) error {
			return database.NewAPITokenRepository(db).Insert(ctx, tokens.Record{
				ID:            "token",
				OwnerUsername: u.Username,
				Name:          "ci",
				Scope:         roles.Admin,
				TokenHash:     "hash",
				Prefix:        "p",
				CreatedAt:     time.Now(),
			})
		}},
	}
}

// setUp makes an administrator, the caller, and an account for w to change.
// The context is the caller's session.
func (w accessWrite) setUp(t *testing.T) (*database.DB, *users.User, context.Context) {
	t.Helper()
	db, closeDB := testDB(t)
	t.Cleanup(closeDB)
	for _, name := range []string{"caller", "other"} {
		if _, err := db.CreateUser(t.Context(), name, "hash", roles.Admin); err != nil {
			t.Fatal(err)
		}
	}
	target, err := db.CreateUser(t.Context(), "target", "hash", roles.Viewer)
	if err != nil {
		t.Fatal(err)
	}
	if w.prepare != nil {
		if err = w.prepare(t.Context(), db, target); err != nil {
			t.Fatal(err)
		}
	}
	epoch, err := db.GetTokenVersion(t.Context(), "caller")
	if err != nil {
		t.Fatal(err)
	}
	return db, target, users.WithCaller(
		t.Context(),
		users.Caller{Username: "caller", Epoch: uint64(epoch), Role: roles.Admin},
	)
}

// TestAccessWritesCheckTheCaller: every write that changes who can use Seed is
// made while the caller's session is in force and their role unchanged, or when
// there is no session. An API token never makes one.
func TestAccessWritesCheckTheCaller(t *testing.T) {
	off := false
	ended := map[string]func(ctx context.Context, db *database.DB) error{
		"password": func(ctx context.Context, db *database.DB) error {
			return db.UpdateUserPassword(ctx, "caller", "new-hash", false)
		},
		"reset": func(ctx context.Context, db *database.DB) error {
			return db.ResetCredentials(ctx, "caller", "new-hash")
		},
		"deactivated": func(ctx context.Context, db *database.DB) error {
			_, err := db.ChangeUser(ctx, "caller", users.Change{Active: &off})
			return err
		},
		"role": func(ctx context.Context, db *database.DB) error {
			_, err := db.ChangeUser(ctx, "caller", users.Change{Role: roles.Operator})
			return err
		},
		"removed": func(ctx context.Context, db *database.DB) error { return db.DeleteUser(ctx, "caller") },
	}
	for _, w := range accessWrites() {
		t.Run(w.name+"/in force", func(t *testing.T) {
			db, target, ctx := w.setUp(t)
			if err := w.write(ctx, db, target); err != nil {
				t.Errorf("from a session in force: %v", err)
			}
		})
		t.Run(w.name+"/no session", func(t *testing.T) {
			db, target, _ := w.setUp(t)
			if err := w.write(t.Context(), db, target); err != nil {
				t.Errorf("without a session: %v", err)
			}
		})
		t.Run(w.name+"/API token", func(t *testing.T) {
			db, target, _ := w.setUp(t)
			ctx := auth.WithAPITokenAuth(t.Context())
			if err := w.write(ctx, db, target); !errors.Is(err, users.ErrSessionEnded) {
				t.Errorf("err = %v, want ErrSessionEnded", err)
			}
		})
		for how, end := range ended {
			t.Run(w.name+"/"+how, func(t *testing.T) { w.refusedAfter(t, end) })
		}
	}
}

func (w accessWrite) refusedAfter(t *testing.T, end func(context.Context, *database.DB) error) {
	t.Helper()
	db, target, ctx := w.setUp(t)
	if err := end(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	if err := w.write(ctx, db, target); !errors.Is(err, users.ErrSessionEnded) {
		t.Fatalf("err = %v, want ErrSessionEnded", err)
	}
	// Nothing was written: the same write still has its work to do.
	if err := w.write(t.Context(), db, target); err != nil {
		t.Errorf("the refused write left something behind: %v", err)
	}
}

// TestAddingAFactorKeepsTheSession: turning TOTP on, or adding a passkey, does
// not end the session it is done from.
func TestAddingAFactorKeepsTheSession(t *testing.T) {
	db, _, ctx := accessWrite{}.setUp(t)
	caller, err := db.GetUser(ctx, "caller")
	if err != nil {
		t.Fatal(err)
	}
	if err = db.EnrolTOTP(ctx, "caller", "secret"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.AddWebAuthnCredential(ctx, caller.ID,
		mfa.WebAuthnCredential{CredentialID: []byte("credential"), Record: []byte("{}")}); err != nil {
		t.Fatal(err)
	}
	if err = db.DisableTOTP(ctx, "caller"); err != nil {
		t.Errorf("a further change from the same session: %v", err)
	}
}
