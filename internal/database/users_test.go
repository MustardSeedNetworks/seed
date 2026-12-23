package database_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
)

// userCRUDTestDB holds test dependencies for user CRUD tests.
type userCRUDTestDB struct {
	db  *database.DB
	ctx context.Context
}

// setupUserCRUDTest creates a test database for user CRUD tests.
func setupUserCRUDTest(t *testing.T) *userCRUDTestDB {
	t.Helper()

	db, openErr := database.Open(dbtest.Path(t))
	if openErr != nil {
		t.Fatalf("Failed to open database: %v", openErr)
	}

	t.Cleanup(func() { _ = db.Close() })

	return &userCRUDTestDB{
		db:  db,
		ctx: context.Background(),
	}
}

// createTestUser creates a user and fails the test if an error occurs.
func (uct *userCRUDTestDB) createTestUser(t *testing.T, username, passwordHash, role string) *users.User {
	t.Helper()

	user, err := uct.db.CreateUser(uct.ctx, username, passwordHash, role)
	if err != nil {
		t.Fatalf("Failed to create user: %v", err)
	}
	return user
}

// getTestUser retrieves a user and fails the test if an error occurs.
func (uct *userCRUDTestDB) getTestUser(t *testing.T, username string) *users.User {
	t.Helper()

	user, err := uct.db.GetUser(uct.ctx, username)
	if err != nil {
		t.Fatalf("Failed to get user: %v", err)
	}
	return user
}

// assertUserFields validates common user field expectations.
func assertUserFields(t *testing.T, user *users.User, expectedUsername, expectedRole string) {
	t.Helper()

	if user.Username != expectedUsername {
		t.Errorf("Expected username %q, got %q", expectedUsername, user.Username)
	}
	if user.Role != expectedRole {
		t.Errorf("Expected role %q, got %q", expectedRole, user.Role)
	}
}

// assertUserActive checks that a user is active with expected token version.
func assertUserActive(t *testing.T, user *users.User, expectedTokenVersion int) {
	t.Helper()

	if !user.IsActive {
		t.Error("Expected user to be active")
	}
	if user.TokenVersion != expectedTokenVersion {
		t.Errorf("Expected token version %d, got %d", expectedTokenVersion, user.TokenVersion)
	}
}

// assertExpectedError checks that an error matches the expected error.
func assertExpectedError(t *testing.T, got, want error) {
	t.Helper()

	if !errors.Is(got, want) {
		t.Errorf("Expected error %v, got %v", want, got)
	}
}

// assertTokenVersion checks that the token version matches expected.
func assertTokenVersion(t *testing.T, got, want int) {
	t.Helper()

	if got != want {
		t.Errorf("Expected token version %d, got %d", want, got)
	}
}

// assertPasswordHash checks that the password hash matches expected.
func assertPasswordHash(t *testing.T, user *users.User, expected string) {
	t.Helper()

	if user.PasswordHash != expected {
		t.Errorf("Expected password hash %q, got %q", expected, user.PasswordHash)
	}
}

// assertUserCount checks that the user count matches expected.
func assertUserCount(t *testing.T, uct *userCRUDTestDB, expected int) {
	t.Helper()

	count, err := uct.db.GetUserCount(uct.ctx)
	if err != nil {
		t.Fatalf("Failed to get user count: %v", err)
	}
	if count != expected {
		t.Errorf("Expected %d user(s), got %d", expected, count)
	}
}

// Only a completed passkey recovery clears a failed-login lock (hub ruling on
// seed#4284). An admin reset or a self change sets the password and leaves the
// lock in place.
func TestPasswordChangeLockout(t *testing.T) {
	tests := []struct {
		name       string
		set        func(*database.DB, context.Context, string, string) error
		wantLocked bool
	}{
		{"update keeps the lock", func(db *database.DB, ctx context.Context, name, hash string) error {
			return db.UpdateUserPassword(ctx, name, hash, false)
		}, true},
		{"passkey recovery clears it", (*database.DB).RecoverUserPassword, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uct := setupUserCRUDTest(t)
			if _, err := uct.db.CreateUser(uct.ctx, "admin", "$2a$10$locked", "admin"); err != nil {
				t.Fatalf("Failed to create user: %v", err)
			}
			locked, err := uct.db.RecordLoginFailure(uct.ctx, "admin", 1, time.Hour)
			if err != nil || !locked {
				t.Fatalf("RecordLoginFailure = %v, %v; want locked", locked, err)
			}
			if err = tt.set(uct.db, uct.ctx, "admin", "$2a$10$new"); err != nil {
				t.Fatalf("set password: %v", err)
			}
			if locked, err = uct.db.IsUserLocked(uct.ctx, "admin"); err != nil || locked != tt.wantLocked {
				t.Fatalf("IsUserLocked = %v, %v; want %v", locked, err, tt.wantLocked)
			}
			if err = tt.set(uct.db, uct.ctx, "nobody", "$2a$10$new"); !errors.Is(err, users.ErrUserNotFound) {
				t.Errorf("unknown user: got %v, want ErrUserNotFound", err)
			}
		})
	}
}

func TestUserCRUD(t *testing.T) {
	uct := setupUserCRUDTest(t)

	t.Run("CreateUser", func(t *testing.T) {
		user := uct.createTestUser(t, "admin", "$2a$10$hashedpassword", "admin")
		assertUserFields(t, user, "admin", "admin")
		assertUserActive(t, user, 1)
	})

	t.Run("CreateDuplicateUser", func(t *testing.T) {
		_, err := uct.db.CreateUser(uct.ctx, "admin", "$2a$10$anotherpassword", "admin")
		assertExpectedError(t, err, users.ErrUserExists)
	})

	t.Run("GetUser", func(t *testing.T) {
		user := uct.getTestUser(t, "admin")
		assertUserFields(t, user, "admin", "admin")
	})

	t.Run("GetNonexistentUser", func(t *testing.T) {
		_, err := uct.db.GetUser(uct.ctx, "nonexistent")
		assertExpectedError(t, err, users.ErrUserNotFound)
	})

	t.Run("UpdateUserPassword", func(t *testing.T) {
		newHash := "$2a$10$newhash"
		err := uct.db.UpdateUserPassword(uct.ctx, "admin", newHash, false)
		if err != nil {
			t.Fatalf("Failed to update password: %v", err)
		}

		user := uct.getTestUser(t, "admin")
		assertPasswordHash(t, user, newHash)
		assertTokenVersion(t, user.TokenVersion, 2)
	})

	t.Run("UpdateNonexistentUserPassword", func(t *testing.T) {
		err := uct.db.UpdateUserPassword(uct.ctx, "nonexistent", "$2a$10$hash", false)
		assertExpectedError(t, err, users.ErrUserNotFound)
	})

	t.Run("GetUserCount", func(t *testing.T) {
		assertUserCount(t, uct, 1)
	})

	t.Run("GetTokenVersion", func(t *testing.T) {
		version, err := uct.db.GetTokenVersion(uct.ctx, "admin")
		if err != nil {
			t.Fatalf("Failed to get token version: %v", err)
		}
		assertTokenVersion(t, version, 2)
	})

	t.Run("IncrementTokenVersion", func(t *testing.T) {
		err := uct.db.IncrementTokenVersion(uct.ctx, "admin")
		if err != nil {
			t.Fatalf("Failed to increment token version: %v", err)
		}

		version, err := uct.db.GetTokenVersion(uct.ctx, "admin")
		if err != nil {
			t.Fatalf("Failed to get token version: %v", err)
		}
		assertTokenVersion(t, version, 3)
	})
}

// loginTrackingTestDB holds test dependencies for login tracking tests.
type loginTrackingTestDB struct {
	db       *database.DB
	ctx      context.Context
	username string
}

// setupLoginTrackingTest creates a test database and user for login tracking tests.
func setupLoginTrackingTest(t *testing.T) *loginTrackingTestDB {
	t.Helper()

	db, openErr := database.Open(dbtest.Path(t))
	if openErr != nil {
		t.Fatalf("Failed to open database: %v", openErr)
	}

	t.Cleanup(func() { _ = db.Close() })

	ctx := context.Background()
	username := "testuser"

	_, createErr := db.CreateUser(ctx, username, "$2a$10$hash", "admin")
	if createErr != nil {
		t.Fatalf("Failed to create user: %v", createErr)
	}

	return &loginTrackingTestDB{
		db:       db,
		ctx:      ctx,
		username: username,
	}
}

// recordFailures records n login failures and returns whether the last attempt caused a lock.
func (ltd *loginTrackingTestDB) recordFailures(t *testing.T, count int) bool {
	t.Helper()

	var lastLocked bool
	for range count {
		locked, err := ltd.db.RecordLoginFailure(ltd.ctx, ltd.username, 5, 15*time.Minute)
		if err != nil {
			t.Fatalf("Failed to record login failure: %v", err)
		}
		lastLocked = locked
	}
	return lastLocked
}

// assertFailedAttempts verifies the user has the expected number of failed attempts.
func (ltd *loginTrackingTestDB) assertFailedAttempts(t *testing.T, expected int) {
	t.Helper()

	user, err := ltd.db.GetUser(ltd.ctx, ltd.username)
	if err != nil {
		t.Fatalf("Failed to get user: %v", err)
	}
	if user.FailedAttempts != expected {
		t.Errorf("Expected %d failed attempts, got %d", expected, user.FailedAttempts)
	}
}

// assertLockStatus verifies the user's lock status matches the expected value.
func (ltd *loginTrackingTestDB) assertLockStatus(t *testing.T, expectedLocked bool) {
	t.Helper()

	isLocked, err := ltd.db.IsUserLocked(ltd.ctx, ltd.username)
	if err != nil {
		t.Fatalf("Failed to check lock status: %v", err)
	}
	if isLocked != expectedLocked {
		if expectedLocked {
			t.Error("Expected user to be locked")
		} else {
			t.Error("Expected user to be unlocked")
		}
	}
}

// recordLoginSuccess records a successful login for the test user.
func (ltd *loginTrackingTestDB) recordLoginSuccess(t *testing.T) {
	t.Helper()

	err := ltd.db.RecordLoginSuccess(ltd.ctx, ltd.username)
	if err != nil {
		t.Fatalf("Failed to record login success: %v", err)
	}
}

func TestLoginTracking(t *testing.T) {
	t.Run("RecordLoginSuccess", func(t *testing.T) {
		ltd := setupLoginTrackingTest(t)
		ltd.recordLoginSuccess(t)

		user, err := ltd.db.GetUser(ltd.ctx, ltd.username)
		if err != nil {
			t.Fatalf("Failed to get user: %v", err)
		}

		if user.LastLogin == nil {
			t.Error("Expected LastLogin to be set")
		}
		ltd.assertFailedAttempts(t, 0)
	})

	t.Run("RecordLoginFailure", func(t *testing.T) {
		ltd := setupLoginTrackingTest(t)
		locked := ltd.recordFailures(t, 2)

		if locked {
			t.Error("Should not be locked after 2 attempts")
		}
		ltd.assertFailedAttempts(t, 2)
	})

	t.Run("AccountLockAfterMaxAttempts", func(t *testing.T) {
		ltd := setupLoginTrackingTest(t)

		// Record 5 failures to trigger lock (threshold is 5)
		locked := ltd.recordFailures(t, 5)
		if !locked {
			t.Error("Should be locked after 5 total attempts")
		}

		ltd.assertLockStatus(t, true)
	})

	t.Run("SuccessfulLoginClearsLock", func(t *testing.T) {
		ltd := setupLoginTrackingTest(t)

		// Lock the account first
		ltd.recordFailures(t, 5)
		ltd.assertLockStatus(t, true)

		// Successful login should clear lock
		ltd.recordLoginSuccess(t)
		ltd.assertLockStatus(t, false)
		ltd.assertFailedAttempts(t, 0)
	})
}

// TestRestoreBootstrapAdmin covers the startup step that rebuilds the
// config's admin: only a users table with no admin gets it back, so an admin
// another admin deleted stays deleted.
func TestRestoreBootstrapAdmin(t *testing.T) {
	t.Parallel()
	const configHash = "$argon2id$config"
	tests := []struct {
		name        string
		existing    map[string]string // username -> role
		wantCreated bool
		wantRole    string // role of "admin" afterwards; "" means absent
		wantHash    string
	}{
		{name: "empty table", wantCreated: true, wantRole: roles.Admin, wantHash: configHash},
		{
			name:     "admin already present",
			existing: map[string]string{"admin": roles.Admin},
			wantRole: roles.Admin, wantHash: "$argon2id$stored",
		},
		{
			name:     "config admin deleted, another admin remains",
			existing: map[string]string{"other": roles.Admin, "viewer1": roles.Viewer},
		},
		{
			name:        "only non-admins left",
			existing:    map[string]string{"viewer1": roles.Viewer},
			wantCreated: true, wantRole: roles.Admin, wantHash: configHash,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			db, err := database.Open(dbtest.Path(t))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = db.Close() })
			for name, role := range tt.existing {
				if _, err = db.CreateUser(t.Context(), name, "$argon2id$stored", role); err != nil {
					t.Fatal(err)
				}
			}

			created, err := db.RestoreBootstrapAdmin(t.Context(), "admin", configHash)
			if err != nil {
				t.Fatal(err)
			}
			if created != tt.wantCreated {
				t.Errorf("created = %v, want %v", created, tt.wantCreated)
			}
			assertBootstrapAdmin(t, db, tt.wantRole, tt.wantHash)
		})
	}
}

// assertBootstrapAdmin checks the "admin" row after a restore: absent when
// wantRole is empty, otherwise an active account with that role and hash.
func assertBootstrapAdmin(t *testing.T, db *database.DB, wantRole, wantHash string) {
	t.Helper()
	u, err := db.GetUser(t.Context(), "admin")
	if wantRole == "" {
		if !errors.Is(err, users.ErrUserNotFound) {
			t.Fatalf("admin came back: %+v, err %v", u, err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if u.Role != wantRole || u.PasswordHash != wantHash || !u.IsActive {
		t.Errorf("admin = role %q hash %q active %v, want role %q hash %q active",
			u.Role, u.PasswordHash, u.IsActive, wantRole, wantHash)
	}
}

// closedDBTestDB holds test dependencies for closed database tests.
type closedDBTestDB struct {
	db  *database.DB
	ctx context.Context
}

// setupClosedDBTest creates and closes a test database for closed database tests.
func setupClosedDBTest(t *testing.T) *closedDBTestDB {
	t.Helper()

	db, err := database.Open(dbtest.Path(t))
	if err != nil {
		t.Fatalf("Failed to open database: %v", err)
	}

	// Close the database immediately
	_ = db.Close()

	return &closedDBTestDB{
		db:  db,
		ctx: context.Background(),
	}
}

// assertOperationFails checks that an operation returns an error.
func assertOperationFails(t *testing.T, err error, operation string) {
	t.Helper()

	if err == nil {
		t.Errorf("Expected error on closed database for %s", operation)
	}
}

func TestUserDatabaseClosed(t *testing.T) {
	cdt := setupClosedDBTest(t)

	// All operations should fail on closed database
	_, err := cdt.db.GetUser(cdt.ctx, "admin")
	assertOperationFails(t, err, "GetUser")

	_, err = cdt.db.CreateUser(cdt.ctx, "admin", "hash", "admin")
	assertOperationFails(t, err, "CreateUser")

	err = cdt.db.UpdateUserPassword(cdt.ctx, "admin", "hash", false)
	assertOperationFails(t, err, "UpdateUserPassword")

	_, err = cdt.db.GetUserCount(cdt.ctx)
	assertOperationFails(t, err, "GetUserCount")
}
