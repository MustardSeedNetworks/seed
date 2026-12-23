package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
)

// Valid auth providers (enforced by the DB CHECK constraint).
const (
	AuthProviderLocal = "local"
	AuthProviderOIDC  = "oidc"
)

// userColumns is the users select list scanUser reads, in its order.
const userColumns = `id, username, password_hash, role, is_active, last_login,
		       failed_attempts, locked_until, token_version,
		       auth_provider, oidc_issuer, external_id, email, display_name, client_id,
		       created_at, updated_at`

// scanUser reads one userColumns row.
func scanUser(row rowScanner) (*users.User, error) {
	var u users.User
	var lastLogin, lockedUntil, issuer, externalID, email, displayName sql.NullString
	var createdAt, updatedAt string
	if err := row.Scan(
		&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.IsActive,
		&lastLogin, &u.FailedAttempts, &lockedUntil, &u.TokenVersion,
		&u.AuthProvider, &issuer, &externalID, &email, &displayName, &u.ClientID,
		&createdAt, &updatedAt,
	); err != nil {
		return nil, err
	}
	u.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	u.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt)
	if lastLogin.Valid {
		t, _ := time.Parse(time.RFC3339, lastLogin.String)
		u.LastLogin = &t
	}
	if lockedUntil.Valid {
		t, _ := time.Parse(time.RFC3339, lockedUntil.String)
		u.LockedUntil = &t
	}
	u.OIDCIssuer = issuer.String
	u.ExternalID = externalID.String
	u.Email = email.String
	u.DisplayName = displayName.String
	return &u, nil
}

// GetUser retrieves a user by username.
func (db *DB) GetUser(ctx context.Context, username string) (*users.User, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	if db.closed {
		return nil, errors.New("database is closed")
	}

	user, err := scanUser(db.readConn.QueryRowContext(ctx,
		`SELECT `+userColumns+` FROM users WHERE username = ?`, username))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, users.ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}
	return user, nil
}

// CreateUser creates a new user in the database.
func (db *DB) CreateUser(ctx context.Context, username, passwordHash, role string) (*users.User, error) {
	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return nil, errors.New("database is closed")
	}

	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339)

	result, err := db.writeConn.ExecContext(ctx, `
		INSERT INTO users (username, password_hash, role, is_active, token_version, created_at, updated_at)
		VALUES (?, ?, ?, 1, 1, ?, ?)
	`, username, passwordHash, role, nowStr, nowStr)
	if err != nil {
		// Check for unique constraint violation
		if isUniqueConstraintError(err) {
			return nil, users.ErrUserExists
		}
		return nil, fmt.Errorf("failed to create user: %w", err)
	}

	id, _ := result.LastInsertId()

	return &users.User{
		ID:           id,
		Username:     username,
		PasswordHash: passwordHash,
		Role:         role,
		IsActive:     true,
		TokenVersion: 1,
		AuthProvider: AuthProviderLocal,
		CreatedAt:    now,
		UpdatedAt:    now,
	}, nil
}

// UpdateUserPassword updates a user's password hash and increments token version.
// A failed-login lock stays in place: an admin reset or a self change is not
// proof the locked-out party is back. The user's API tokens keep working unless
// revokeTokens is set.
func (db *DB) UpdateUserPassword(ctx context.Context, username, passwordHash string, revokeTokens bool) error {
	return db.setUserPassword(ctx, username, passwordHash, false, revokeTokens)
}

// RecoverUserPassword is UpdateUserPassword for a completed passkey recovery,
// and also clears the failed-login lock: the user proved the account with a
// passkey, and someone who forgot a password has likely locked it trying. The
// API tokens go too, since whoever recovers an account may be taking it back
// from the person who made them.
func (db *DB) RecoverUserPassword(ctx context.Context, username, passwordHash string) error {
	return db.setUserPassword(ctx, username, passwordHash, true, true)
}

// setUserPassword stores the hash and revokes the tokens in one transaction: a
// new password beside tokens that still work would only look like control.
func (db *DB) setUserPassword(ctx context.Context, username, passwordHash string, unlock, revokeTokens bool) error {
	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return errors.New("database is closed")
	}

	tx, err := db.writeConn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("update password: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC()
	result, err := tx.ExecContext(ctx, `
		UPDATE users
		SET password_hash = ?, token_version = token_version + 1,
		    failed_attempts = CASE WHEN ? THEN 0 ELSE failed_attempts END,
		    locked_until = CASE WHEN ? THEN NULL ELSE locked_until END,
		    updated_at = ?
		WHERE username = ?
	`, passwordHash, unlock, unlock, now.Format(time.RFC3339), username)
	if err != nil {
		return fmt.Errorf("failed to update password: %w", err)
	}
	if rows, _ := result.RowsAffected(); rows == 0 {
		return users.ErrUserNotFound
	}
	if revokeTokens {
		if err = revokeAPITokens(ctx, tx, username, now); err != nil {
			return fmt.Errorf("update password: %w", err)
		}
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("update password: commit: %w", err)
	}
	if unlock {
		delete(db.unsaved, username)
	}
	db.endSessions(username)
	return nil
}

// revokeAPITokens marks every API token username still has in force as revoked.
func revokeAPITokens(ctx context.Context, tx *sql.Tx, username string, now time.Time) error {
	if _, err := tx.ExecContext(ctx, `
		UPDATE api_tokens SET revoked_at = ?
		WHERE owner_username = ? AND revoked_at IS NULL
	`, now.Format(time.RFC3339Nano), username); err != nil {
		return fmt.Errorf("revoke api tokens: %w", err)
	}
	return nil
}

// GetUserCount returns the number of users in the database.
func (db *DB) GetUserCount(ctx context.Context) (int, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	if db.closed {
		return 0, errors.New("database is closed")
	}

	var count int
	err := db.readConn.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count users: %w", err)
	}

	return count, nil
}

// RestoreBootstrapAdmin creates username as an admin with passwordHash when
// the users table holds no admin at all: a new database, or one that was lost
// while the config kept its copy of the admin. Any admin row, active or not,
// means the table is the record, so an admin another admin deleted stays
// deleted. Reports whether it created the account.
func (db *DB) RestoreBootstrapAdmin(ctx context.Context, username, passwordHash string) (bool, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.closed {
		return false, errors.New("database is closed")
	}

	tx, err := db.writeConn.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("restore admin: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var admins int
	if err = tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM users WHERE role = ?`, roles.Admin).Scan(&admins); err != nil {
		return false, fmt.Errorf("restore admin: count admins: %w", err)
	}
	if admins > 0 {
		return false, nil
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err = tx.ExecContext(ctx, `
		INSERT INTO users (username, password_hash, role, is_active, token_version, created_at, updated_at)
		VALUES (?, ?, ?, 1, 1, ?, ?)
	`, username, passwordHash, roles.Admin, now, now); err != nil {
		if isUniqueConstraintError(err) {
			return false, users.ErrUserExists
		}
		return false, fmt.Errorf("restore admin: insert: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return false, fmt.Errorf("restore admin: commit: %w", err)
	}
	return true, nil
}

// ListUsers returns every user, ordered by username.
func (db *DB) ListUsers(ctx context.Context) ([]*users.User, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	if db.closed {
		return nil, errors.New("database is closed")
	}

	rows, err := db.readConn.QueryContext(ctx, `SELECT `+userColumns+` FROM users ORDER BY username`)
	if err != nil {
		return nil, fmt.Errorf("failed to list users: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []*users.User
	for rows.Next() {
		u, scanErr := scanUser(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("failed to scan user row: %w", scanErr)
		}
		out = append(out, u)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("failed to iterate users: %w", rowsErr)
	}
	return out, nil
}

// UpdateUserRole sets a user's role. Refuses to demote the last admin
// (returns users.ErrLastAdmin). The CHECK constraint on the role column would
// reject an invalid role at the DB layer too, but we surface a clean
// Go-level error.
func (db *DB) UpdateUserRole(ctx context.Context, username, role string) error {
	if !roles.IsValid(role) {
		return users.ErrInvalidRole
	}

	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return errors.New("database is closed")
	}

	tx, err := db.writeConn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Fetch current role to detect a demote-from-admin path.
	var currentRole string
	scanErr := tx.QueryRowContext(ctx,
		`SELECT role FROM users WHERE username = ?`, username).Scan(&currentRole)
	if scanErr != nil {
		if errors.Is(scanErr, sql.ErrNoRows) {
			return users.ErrUserNotFound
		}
		return fmt.Errorf("failed to read current role: %w", scanErr)
	}

	if currentRole == roles.Admin && role != roles.Admin {
		var adminCount int
		cntErr := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM users WHERE role = 'admin' AND is_active = 1`).Scan(&adminCount)
		if cntErr != nil {
			return fmt.Errorf("failed to count admins: %w", cntErr)
		}
		if adminCount <= 1 {
			return users.ErrLastAdmin
		}
	}

	now := time.Now().UTC().Format(time.RFC3339)
	res, err := tx.ExecContext(ctx, `
		UPDATE users SET role = ?, updated_at = ? WHERE username = ?
	`, role, now, username)
	if err != nil {
		return fmt.Errorf("failed to update role: %w", err)
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return users.ErrUserNotFound
	}

	if commitErr := tx.Commit(); commitErr != nil {
		return fmt.Errorf("failed to commit role change: %w", commitErr)
	}
	return nil
}

// DeleteUser hard-deletes a user. Refuses to delete the last admin
// (returns users.ErrLastAdmin). The FK cascade on api_tokens automatically
// purges the user's tokens; the user's authenticated sessions are
// already revoked because the FK delete also removes the token_version
// row they verify against (incrementing TokenVersion is unnecessary
// once the row is gone).
//
// Soft-delete via is_active=0 is also supported (use DeactivateUser);
// hard-delete is reserved for "remove this person entirely" actions.
func (db *DB) DeleteUser(ctx context.Context, username string) error {
	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return errors.New("database is closed")
	}

	tx, err := db.writeConn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var role string
	scanErr := tx.QueryRowContext(ctx,
		`SELECT role FROM users WHERE username = ?`, username).Scan(&role)
	if scanErr != nil {
		if errors.Is(scanErr, sql.ErrNoRows) {
			return users.ErrUserNotFound
		}
		return fmt.Errorf("failed to read role: %w", scanErr)
	}

	if role == roles.Admin {
		var adminCount int
		cntErr := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM users WHERE role = 'admin' AND is_active = 1`).Scan(&adminCount)
		if cntErr != nil {
			return fmt.Errorf("failed to count admins: %w", cntErr)
		}
		if adminCount <= 1 {
			return users.ErrLastAdmin
		}
	}

	res, err := tx.ExecContext(ctx, `DELETE FROM users WHERE username = ?`, username)
	if err != nil {
		return fmt.Errorf("failed to delete user: %w", err)
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return users.ErrUserNotFound
	}

	if commitErr := tx.Commit(); commitErr != nil {
		return fmt.Errorf("failed to commit delete: %w", commitErr)
	}
	db.endSessions(username)
	return nil
}

// DeactivateUser sets is_active = 0, increments token_version and revokes
// every API token the user owns, in one transaction, so outstanding sessions
// and tokens stop at once and none come back if the account is reactivated.
// Use this instead of DeleteUser when the user record needs to remain for
// audit trails or reactivation.
func (db *DB) DeactivateUser(ctx context.Context, username string) error {
	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return errors.New("database is closed")
	}

	tx, err := db.writeConn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("deactivate user: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC()
	res, err := tx.ExecContext(ctx, `
		UPDATE users
		SET is_active = 0, token_version = token_version + 1, updated_at = ?
		WHERE username = ?
	`, now.Format(time.RFC3339), username)
	if err != nil {
		return fmt.Errorf("failed to deactivate user: %w", err)
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return users.ErrUserNotFound
	}
	if err = revokeAPITokens(ctx, tx, username, now); err != nil {
		return fmt.Errorf("deactivate user: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("deactivate user: commit: %w", err)
	}
	db.endSessions(username)
	return nil
}

// ReactivateUser sets is_active = 1 and clears the lockout the account may
// have built up while inactive. token_version is left alone: sessions that
// deactivation ended stay ended, and the user signs in again. Deactivation
// revoked every API token, and none is restored: the user mints new ones.
func (db *DB) ReactivateUser(ctx context.Context, username string) error {
	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return errors.New("database is closed")
	}

	now := time.Now().UTC().Format(time.RFC3339)
	res, err := db.writeConn.ExecContext(ctx, `
		UPDATE users
		SET is_active = 1, failed_attempts = 0, locked_until = NULL, updated_at = ?
		WHERE username = ? AND is_active = 0
	`, now, username)
	if err != nil {
		return fmt.Errorf("failed to reactivate user: %w", err)
	}
	if rows, _ := res.RowsAffected(); rows > 0 {
		delete(db.unsaved, username)
		return nil
	}
	var exists int
	err = db.writeConn.QueryRowContext(ctx, `SELECT 1 FROM users WHERE username = ?`, username).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return users.ErrUserNotFound
	}
	if err != nil {
		return fmt.Errorf("failed to read user: %w", err)
	}
	return nil
}

// Note: isUniqueConstraintError is defined in repository_profiles.go
