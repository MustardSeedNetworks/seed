package app_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
)

// TestTOTPNeedsTheCredentialKeyring: without one, enrolment is refused rather
// than storing the secret in plaintext.
func TestTOTPNeedsTheCredentialKeyring(t *testing.T) {
	t.Parallel()
	db, err := database.Open(dbtest.Path(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.CreateUser(t.Context(), "bob", "$argon2id$x", roles.Viewer)
	require.NoError(t, err)

	cfg, persist := config.DefaultConfig(), app.NewPersistence(db)
	store := app.NewMFAStore(func() *app.Persistence { return persist }, func() *config.Config { return cfg })
	require.ErrorIs(t, store.EnrolTOTP(t.Context(), "bob", "JBSWY3DPEHPK3PXP"), config.ErrKeyringUnavailable)
}

// TestClearUnsealedTOTPSecrets: a secret stored in plaintext is erased from the
// account and TOTP stays on, a sealed one is left alone, and a second start finds
// nothing.
func TestClearUnsealedTOTPSecrets(t *testing.T) {
	t.Parallel()
	const plain = "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"
	db, err := database.Open(dbtest.Path(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	for _, name := range []string{"alice", "bob"} {
		_, err = db.CreateUser(t.Context(), name, "$argon2id$x", roles.Viewer)
		require.NoError(t, err)
	}
	cfg, persist := config.DefaultConfig(), app.NewPersistence(db)
	require.NoError(t, cfg.InitCredentialKeyring(t.TempDir()))
	store := app.NewMFAStore(func() *app.Persistence { return persist }, func() *config.Config { return cfg })
	require.NoError(t, db.EnrolTOTP(t.Context(), "alice", plain))
	require.NoError(t, store.EnrolTOTP(t.Context(), "bob", plain))

	cleared, err := app.ClearUnsealedTOTPSecrets(t.Context(), persist)
	require.NoError(t, err)
	assert.Equal(t, []string{"alice"}, cleared)
	stored, enabled, err := db.GetTOTP(t.Context(), "alice")
	require.NoError(t, err)
	assert.True(t, enabled, "the password alone would open the account")
	assert.Empty(t, stored)
	var version, audited int
	require.NoError(t, db.QueryRow(t.Context(), `SELECT token_version,
		(SELECT COUNT(*) FROM audit_log WHERE action = 'auth.mfa.updated' AND resource_id = 'alice')
		FROM users WHERE username = 'alice'`).Scan(&version, &audited))
	assert.Equal(t, 2, version, "a session outlives the secret")
	assert.Equal(t, 1, audited)
	secret, enabled, err := store.GetTOTP(t.Context(), "bob")
	require.NoError(t, err)
	assert.True(t, enabled)
	assert.Equal(t, plain, secret)
	cleared, err = app.ClearUnsealedTOTPSecrets(t.Context(), persist)
	require.NoError(t, err)
	assert.Empty(t, cleared)
}
