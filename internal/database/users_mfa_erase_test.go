package database_test

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
)

// onDisk reports whether value is in the database file or its WAL.
func onDisk(t *testing.T, path, value string) bool {
	t.Helper()
	for _, file := range []string{path, path + "-wal"} {
		content, err := os.ReadFile(file)
		if !os.IsNotExist(err) {
			require.NoError(t, err)
		}
		if strings.Contains(string(content), value) {
			return true
		}
	}
	return false
}

// TestClearTOTPSecretsLeavesNoneOnDisk: an erased secret is gone from the
// files, not only from the row, and values replaced after it are too.
func TestClearTOTPSecretsLeavesNoneOnDisk(t *testing.T) {
	t.Parallel()
	const secret, replaced = "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP", "$argon2id$the-password-before"
	path := dbtest.Path(t)
	db, err := database.Open(path)
	require.NoError(t, err)
	for _, name := range []string{"alice", "bob"} {
		_, err = db.CreateUser(t.Context(), name, replaced, roles.Viewer)
		require.NoError(t, err)
		require.NoError(t, db.EnrolTOTP(t.Context(), name, secret))
	}
	require.NoError(t, db.Close())
	require.True(t, onDisk(t, path, secret))

	db, err = database.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	names, err := db.ClearTOTPSecrets(t.Context(), func(string) bool { return false })
	require.NoError(t, err)
	require.Len(t, names, 2)
	assert.False(t, onDisk(t, path, secret), "the erased secret is still in the files")

	_, err = db.Exec(t.Context(), `UPDATE users SET password_hash = 'x'`)
	require.NoError(t, err)
	require.NoError(t, db.Close())
	assert.False(t, onDisk(t, path, replaced), "a value replaced after the erase is still in the files")
}
