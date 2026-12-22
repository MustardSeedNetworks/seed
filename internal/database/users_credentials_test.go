package database_test

import (
	"errors"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/identity/mfa"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
)

// ResetCredentials is the one write behind setup on an existing admin and
// behind recovery: the new hash, no TOTP (enrolled or staged), no passkeys, a
// bumped token version and no lockout, all or nothing.
func TestResetCredentials(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db, err := database.Open(dbtest.Path(t))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	admin, err := db.CreateUser(ctx, "admin", "old-hash", roles.Admin)
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	other, err := db.CreateUser(ctx, "operator1", "other-hash", roles.Operator)
	if err != nil {
		t.Fatalf("create operator: %v", err)
	}
	for _, u := range []*users.User{admin, other} {
		if err = db.SetTOTPSecret(ctx, u.Username, "JBSWY3DPEHPK3PXP"); err != nil {
			t.Fatal(err)
		}
		if _, err = db.AddWebAuthnCredential(ctx, u.ID,
			mfa.WebAuthnCredential{CredentialID: []byte(u.Username), Record: []byte("{}")}); err != nil {
			t.Fatal(err)
		}
	}
	if err = db.EnableTOTP(ctx, "admin"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.RecordLoginFailure(ctx, "admin", 1, time.Hour); err != nil {
		t.Fatal(err)
	}
	if locked, _ := db.IsUserLocked(ctx, "admin"); !locked {
		t.Fatal("precondition: admin should be locked")
	}
	before, err := db.GetTokenVersion(ctx, "admin")
	if err != nil {
		t.Fatal(err)
	}

	if err = db.ResetCredentials(ctx, "admin", "new-hash"); err != nil {
		t.Fatalf("ResetCredentials: %v", err)
	}

	assertCredentialsReset(t, db, admin.ID, before)
	assertFactorsKept(t, db, other.ID)

	if err = db.ResetCredentials(ctx, "ghost", "x"); !errors.Is(err, users.ErrUserNotFound) {
		t.Errorf("unknown user: err = %v, want ErrUserNotFound", err)
	}
}

func assertCredentialsReset(t *testing.T, db *database.DB, adminID int64, versionBefore int) {
	t.Helper()
	ctx := t.Context()
	if got, _ := db.GetUser(ctx, "admin"); got == nil || got.PasswordHash != "new-hash" {
		t.Errorf("hash not replaced: %+v", got)
	}
	if secret, enabled, _ := db.GetTOTP(ctx, "admin"); secret != "" || enabled {
		t.Errorf("TOTP survived: secret %q enabled %v", secret, enabled)
	}
	if creds, _ := db.ListWebAuthnCredentials(ctx, adminID); len(creds) != 0 {
		t.Errorf("passkeys survived: %d", len(creds))
	}
	if after, _ := db.GetTokenVersion(ctx, "admin"); after <= versionBefore {
		t.Errorf("token version %d -> %d, want a bump so every session ends", versionBefore, after)
	}
	if locked, _ := db.IsUserLocked(ctx, "admin"); locked {
		t.Error("admin still locked after a reset")
	}
}

// assertFactorsKept checks nobody else's factors were touched.
func assertFactorsKept(t *testing.T, db *database.DB, otherID int64) {
	t.Helper()
	if secret, _, _ := db.GetTOTP(t.Context(), "operator1"); secret == "" {
		t.Error("another user's TOTP was cleared")
	}
	if creds, _ := db.ListWebAuthnCredentials(t.Context(), otherID); len(creds) != 1 {
		t.Errorf("another user's passkeys = %d, want 1", len(creds))
	}
}

// ClaimAdmin is ResetCredentials for first-run setup over a kept database: the
// claimer may pick the name of an existing operator, viewer or deactivated
// account, and must come out an active admin with that account's old factors
// gone.
func TestClaimAdmin(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db, err := database.Open(dbtest.Path(t))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	viewer, err := db.CreateUser(ctx, "kris", "old-hash", roles.Viewer)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.SetTOTPSecret(ctx, "kris", "JBSWY3DPEHPK3PXP"); err != nil {
		t.Fatal(err)
	}
	if err = db.DeactivateUser(ctx, "kris"); err != nil {
		t.Fatal(err)
	}

	if err = db.ClaimAdmin(ctx, "kris", "new-hash"); err != nil {
		t.Fatalf("ClaimAdmin: %v", err)
	}
	got, err := db.GetUser(ctx, "kris")
	if err != nil {
		t.Fatal(err)
	}
	if got.Role != roles.Admin || !got.IsActive || got.PasswordHash != "new-hash" {
		t.Errorf("claimed account = role %q active %v hash %q, want an active admin with the new hash",
			got.Role, got.IsActive, got.PasswordHash)
	}
	if got.TokenVersion <= viewer.TokenVersion {
		t.Errorf("token version %d -> %d, want a bump", viewer.TokenVersion, got.TokenVersion)
	}
	if secret, _, _ := db.GetTOTP(ctx, "kris"); secret != "" {
		t.Error("TOTP survived the claim")
	}
	if err = db.ClaimAdmin(ctx, "ghost", "x"); !errors.Is(err, users.ErrUserNotFound) {
		t.Errorf("unknown user: err = %v, want ErrUserNotFound", err)
	}
}

// A lock expiry that cannot be read is an error, never "not locked".
func TestIsUserLockedReportsAnUnreadableExpiry(t *testing.T) {
	uct := setupUserCRUDTest(t)
	if _, err := uct.db.CreateUser(uct.ctx, "admin", "$2a$10$locked", "admin"); err != nil {
		t.Fatalf("create user: %v", err)
	}
	if _, err := uct.db.Exec(
		uct.ctx,
		`UPDATE users SET locked_until = 'garbled' WHERE username = 'admin'`,
	); err != nil {
		t.Fatalf("garble the expiry: %v", err)
	}
	if locked, err := uct.db.IsUserLocked(uct.ctx, "admin"); err == nil {
		t.Errorf("IsUserLocked = %v, nil; want an error", locked)
	}
}
