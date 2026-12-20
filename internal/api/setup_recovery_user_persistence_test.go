package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	fndpw "github.com/MustardSeedNetworks/roots/pkg/password"
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"

	"github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/testutil"
)

const persistedPassword = "MySecure123!Pass"

// TestSetupAndRecoveryPersistTheAdminUser pins the user-store seam of the
// first-run setup and password-recovery handlers: both create the admin row,
// or make an existing one an active admin with the new password, and both
// still succeed with no database. The auth manager carries no UserStore here, so any
// row written comes from the handler itself.
func TestSetupAndRecoveryPersistTheAdminUser(t *testing.T) {
	for _, state := range []string{"no database", "no user row", "existing user row"} {
		t.Run("setup/"+state, func(t *testing.T) { checkSetupPersistence(t, state) })
		t.Run("recovery/"+state, func(t *testing.T) { checkRecoveryPersistence(t, state) })
	}
}

func newPersistenceServer(t *testing.T, state string) (*api.Server, *database.DB, string) {
	t.Helper()
	username := testutil.GetTestDefaults().Auth.Username
	cfg := testutil.NewConfigBuilder().WithAuth(username, auth.SetupModePlaceholder).Build()
	server := api.NewTestServerWithConfig(cfg)
	server.SetUpdateDir(t.TempDir())
	t.Cleanup(server.Close)
	if state == "no database" {
		return server, nil, username
	}
	db, err := database.Open(dbtest.Path(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	if state == "existing user row" {
		_, err = db.CreateUser(t.Context(), username, "$2a$10$stale", "operator")
		require.NoError(t, err)
	}
	api.SetTestPersistence(server, app.NewPersistence(db))
	return server, db, username
}

func checkSetupPersistence(t *testing.T, state string) {
	t.Helper()
	server, db, username := newPersistenceServer(t, state)
	setupToken := api.IssueSetupToken(t, server)
	body, err := json.Marshal(
		setupcode.CompleteRequest{
			Username: username,
			Password: persistedPassword,
			Code:     setupToken,
			Updates:  setupcode.UpdatesOn,
		},
	)
	require.NoError(t, err)
	w := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/setup/complete", bytes.NewReader(body))
	server.HandleSetupComplete(w, request)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	if db == nil {
		return
	}
	// Setup makes whoever claims the install an admin, even over an existing
	// operator row of the same name.
	assertPersistedPassword(t, db, username, "admin")
}

func checkRecoveryPersistence(t *testing.T, state string) {
	t.Helper()
	server, db, username := newPersistenceServer(t, state)
	token := api.RequestRecoveryToken(t, server)
	body, err := json.Marshal(map[string]string{"token": token, "password": persistedPassword})
	require.NoError(t, err)
	w := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/recovery/complete", bytes.NewReader(body))
	server.HandleRecoveryComplete(w, request)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	if db == nil {
		return
	}
	// Recovery proves control of the host, so like setup it leaves an admin
	// that signs in: recreated if another admin deleted it, promoted if one
	// demoted it.
	assertPersistedPassword(t, db, username, "admin")
}

func assertPersistedPassword(t *testing.T, db *database.DB, username, wantRole string) {
	t.Helper()
	user, err := db.GetUser(t.Context(), username)
	require.NoError(t, err)
	require.Equal(t, wantRole, user.Role)
	ok, err := fndpw.Verify(user.PasswordHash, persistedPassword)
	require.NoError(t, err)
	require.True(t, ok)
}
