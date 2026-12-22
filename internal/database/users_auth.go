package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/identity/users"
)

// unsavedFailures counts the failed sign-ins on one account that could not be
// written, and when the lock they led to ends.
type unsavedFailures struct {
	count       int
	lockedUntil time.Time
}

// RecordLoginSuccess records a successful login.
func (db *DB) RecordLoginSuccess(ctx context.Context, username string) error {
	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return errors.New("database is closed")
	}

	now := time.Now().UTC().Format(time.RFC3339)

	_, err := db.writeConn.ExecContext(ctx, `
		UPDATE users
		SET last_login = ?, failed_attempts = 0, locked_until = NULL, updated_at = ?
		WHERE username = ?
	`, now, now, username)
	if err != nil {
		return err
	}
	delete(db.unsaved, username)
	return nil
}

// RecordLoginFailure records a failed login attempt.
// Returns true if the account is now locked. When the write fails the attempt
// is kept in memory, where it counts toward the lock with the saved ones, and
// the error is returned.
func (db *DB) RecordLoginFailure(
	ctx context.Context,
	username string,
	maxAttempts int,
	lockDuration time.Duration,
) (bool, error) {
	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return false, errors.New("database is closed")
	}

	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339)

	// Get current failed attempts
	var failedAttempts int
	err := db.readConn.QueryRowContext(ctx, `
		SELECT failed_attempts FROM users WHERE username = ?
	`, username).Scan(&failedAttempts)

	if errors.Is(err, sql.ErrNoRows) {
		return false, nil // User doesn't exist, don't reveal this
	}
	pending := db.unsaved[username]
	pending.count++
	newAttempts := failedAttempts + pending.count
	var lockedUntil *string

	if newAttempts >= maxAttempts {
		pending.lockedUntil = now.Add(lockDuration)
		lockTime := pending.lockedUntil.Format(time.RFC3339)
		lockedUntil = &lockTime
	}
	if err != nil {
		db.unsaved[username] = pending
		return lockedUntil != nil, fmt.Errorf("failed to get user: %w", err)
	}

	_, err = db.writeConn.ExecContext(ctx, `
		UPDATE users
		SET failed_attempts = ?, locked_until = ?, updated_at = ?
		WHERE username = ?
	`, newAttempts, lockedUntil, nowStr, username)
	if err != nil {
		db.unsaved[username] = pending
		return lockedUntil != nil, fmt.Errorf("failed to record login failure: %w", err)
	}
	delete(db.unsaved, username)

	return lockedUntil != nil, nil
}

// IsUserLocked checks if a user account is locked.
func (db *DB) IsUserLocked(ctx context.Context, username string) (bool, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	if db.closed {
		return false, errors.New("database is closed")
	}

	if time.Now().Before(db.unsaved[username].lockedUntil) {
		return true, nil
	}

	var lockedUntil sql.NullString
	err := db.readConn.QueryRowContext(ctx, `
		SELECT locked_until FROM users WHERE username = ?
	`, username).Scan(&lockedUntil)

	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("failed to check lock status: %w", err)
	}

	if !lockedUntil.Valid {
		return false, nil
	}

	lockTime, err := time.Parse(time.RFC3339, lockedUntil.String)
	if err != nil {
		return false, fmt.Errorf("failed to read lock expiry: %w", err)
	}

	return time.Now().Before(lockTime), nil
}

// GetClientID returns the id of the client that owns a user. It is the
// source of truth the session's client claim is minted from, so it never
// substitutes a default: an unknown user is users.ErrUserNotFound, not tenant zero.
func (db *DB) GetClientID(ctx context.Context, username string) (string, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	if db.closed {
		return "", errors.New("database is closed")
	}

	var clientID string
	err := db.readConn.QueryRowContext(ctx, `
		SELECT client_id FROM users WHERE username = ?
	`, username).Scan(&clientID)

	if errors.Is(err, sql.ErrNoRows) {
		return "", users.ErrUserNotFound
	}
	if err != nil {
		return "", fmt.Errorf("failed to get client id: %w", err)
	}
	return clientID, nil
}

// GetTokenVersion returns the current token version for a user: the session
// epoch. A deactivated user has none (users.ErrUserInactive), so no session of
// theirs starts, refreshes or validates.
func (db *DB) GetTokenVersion(ctx context.Context, username string) (int, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	if db.closed {
		return 0, errors.New("database is closed")
	}

	var version, active int
	err := db.readConn.QueryRowContext(ctx, `
		SELECT token_version, is_active FROM users WHERE username = ?
	`, username).Scan(&version, &active)

	if errors.Is(err, sql.ErrNoRows) {
		return 0, users.ErrUserNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("failed to get token version: %w", err)
	}
	if active == 0 {
		return 0, users.ErrUserInactive
	}

	return version, nil
}

// IncrementTokenVersion invalidates all existing tokens for a user.
func (db *DB) IncrementTokenVersion(ctx context.Context, username string) error {
	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return errors.New("database is closed")
	}

	now := time.Now().UTC().Format(time.RFC3339)

	_, err := db.writeConn.ExecContext(ctx, `
		UPDATE users
		SET token_version = token_version + 1, updated_at = ?
		WHERE username = ?
	`, now, username)
	if err != nil {
		return err
	}
	db.endSessions(username)
	return nil
}

// OnSessionsEnded registers fn, called with an account's name after every
// write that moves its token version or removes it. The version already ends
// the account's sessions at their next request; fn lets the session layer drop
// them, and any second-factor step in flight, at once.
func (db *DB) OnSessionsEnded(fn func(username string)) {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.sessionsEnded = fn
}

// endSessions reports usernames to the OnSessionsEnded hook. The caller holds
// db.mu.
func (db *DB) endSessions(usernames ...string) {
	if db.sessionsEnded == nil {
		return
	}
	for _, username := range usernames {
		db.sessionsEnded(username)
	}
}
