// users_mfa.go — TOTP and WebAuthn persistence for the users table.
//
// Wave 3 (task #85). The TOTP columns were added by migration #29 and
// the webauthn_credentials table is owned exclusively by these helpers.

package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/identity/mfa"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
)

// SetTOTPSecret stores a candidate TOTP secret for the user but leaves
// totp_enabled = 0. The two-step "setup then verify" enrolment lives in
// the API layer; this just persists the candidate.
func (db *DB) SetTOTPSecret(ctx context.Context, username, secret string) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.closed {
		return errors.New("database is closed")
	}

	now := time.Now().UTC().Format(time.RFC3339)
	res, err := db.writeConn.ExecContext(ctx, `
		UPDATE users
		SET totp_secret = ?, totp_enabled = 0, updated_at = ?
		WHERE username = ?
	`, secret, now, username)
	if err != nil {
		return fmt.Errorf("set totp secret: %w", err)
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return users.ErrUserNotFound
	}
	return nil
}

// EnableTOTP flips totp_enabled to 1 for the user. Callers MUST have
// already validated a code derived from the stored secret.
func (db *DB) EnableTOTP(ctx context.Context, username string) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.closed {
		return errors.New("database is closed")
	}

	now := time.Now().UTC().Format(time.RFC3339)
	res, err := db.writeConn.ExecContext(ctx, `
		UPDATE users
		SET totp_enabled = 1, updated_at = ?
		WHERE username = ? AND totp_secret IS NOT NULL AND totp_secret != ''
	`, now, username)
	if err != nil {
		return fmt.Errorf("enable totp: %w", err)
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return users.ErrUserNotFound
	}
	return nil
}

// DisableTOTP clears both the secret and the enabled flag.
func (db *DB) DisableTOTP(ctx context.Context, username string) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.closed {
		return errors.New("database is closed")
	}

	now := time.Now().UTC().Format(time.RFC3339)
	res, err := db.writeConn.ExecContext(ctx, `
		UPDATE users
		SET totp_secret = NULL, totp_enabled = 0, updated_at = ?
		WHERE username = ?
	`, now, username)
	if err != nil {
		return fmt.Errorf("disable totp: %w", err)
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return users.ErrUserNotFound
	}
	return nil
}

// GetTOTP returns the stored secret and whether TOTP is enabled for
// the user. A user with totp_enabled=0 may still have a candidate
// secret from an in-progress setup.
func (db *DB) GetTOTP(ctx context.Context, username string) (string, bool, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	if db.closed {
		return "", false, errors.New("database is closed")
	}

	var sec sql.NullString
	var en sql.NullInt64
	scanErr := db.readConn.QueryRowContext(ctx, `
		SELECT totp_secret, totp_enabled FROM users WHERE username = ?
	`, username).Scan(&sec, &en)
	if errors.Is(scanErr, sql.ErrNoRows) {
		return "", false, users.ErrUserNotFound
	}
	if scanErr != nil {
		return "", false, fmt.Errorf("get totp: %w", scanErr)
	}
	return sec.String, en.Valid && en.Int64 == 1, nil
}

// AddWebAuthnCredential inserts a freshly registered authenticator for
// the given user. Returns the assigned row ID.
func (db *DB) AddWebAuthnCredential(
	ctx context.Context, userID int64, cred mfa.WebAuthnCredential,
) (int64, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.closed {
		return 0, errors.New("database is closed")
	}

	now := time.Now().UTC().Format(time.RFC3339)
	res, err := db.writeConn.ExecContext(ctx, `
		INSERT INTO webauthn_credentials (user_id, credential_id, name, record, created_at)
		VALUES (?, ?, ?, ?, ?)
	`, userID, cred.CredentialID, cred.Name, cred.Record, now)
	if err != nil {
		return 0, fmt.Errorf("add webauthn credential: %w", err)
	}
	id, _ := res.LastInsertId()
	return id, nil
}

// ListWebAuthnCredentials returns all credentials registered for the
// given user. The order is by creation time ascending.
func (db *DB) ListWebAuthnCredentials(
	ctx context.Context, userID int64,
) ([]mfa.WebAuthnCredential, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	if db.closed {
		return nil, errors.New("database is closed")
	}

	rows, err := db.readConn.QueryContext(ctx, `
		SELECT id, user_id, credential_id, name, record, created_at, last_used_at
		FROM webauthn_credentials
		WHERE user_id = ?
		ORDER BY created_at ASC
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("list webauthn credentials: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []mfa.WebAuthnCredential
	for rows.Next() {
		var (
			c         mfa.WebAuthnCredential
			createdAt string
			lastUsed  sql.NullString
		)
		if scanErr := rows.Scan(
			&c.ID, &c.UserID, &c.CredentialID, &c.Name, &c.Record, &createdAt, &lastUsed,
		); scanErr != nil {
			return nil, fmt.Errorf("scan webauthn credential: %w", scanErr)
		}
		if t, parseErr := time.Parse(time.RFC3339, createdAt); parseErr == nil {
			c.CreatedAt = t
		}
		if lastUsed.Valid {
			if t, parseErr := time.Parse(time.RFC3339, lastUsed.String); parseErr == nil {
				c.LastUsedAt = &t
			}
		}
		out = append(out, c)
	}
	if iterErr := rows.Err(); iterErr != nil {
		return nil, fmt.Errorf("iterate webauthn credentials: %w", iterErr)
	}
	return out, nil
}

// WebAuthnCredentialOwner returns the username a credential is registered
// to, or mfa.ErrCredentialNotFound.
func (db *DB) WebAuthnCredentialOwner(ctx context.Context, credentialID []byte) (string, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	if db.closed {
		return "", errors.New("database is closed")
	}

	var username string
	err := db.readConn.QueryRowContext(ctx, `
		SELECT u.username
		FROM webauthn_credentials c JOIN users u ON u.id = c.user_id
		WHERE c.credential_id = ?
	`, credentialID).Scan(&username)
	if errors.Is(err, sql.ErrNoRows) {
		return "", mfa.ErrCredentialNotFound
	}
	if err != nil {
		return "", fmt.Errorf("webauthn credential owner: %w", err)
	}
	return username, nil
}

// UpdateWebAuthnCredential replaces the stored record after a sign-in (its
// sign count and flags move with every assertion) and bumps last_used_at.
func (db *DB) UpdateWebAuthnCredential(ctx context.Context, credentialID, record []byte) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.closed {
		return errors.New("database is closed")
	}

	now := time.Now().UTC().Format(time.RFC3339)
	res, err := db.writeConn.ExecContext(ctx, `
		UPDATE webauthn_credentials
		SET record = ?, last_used_at = ?
		WHERE credential_id = ?
	`, record, now, credentialID)
	if err != nil {
		return fmt.Errorf("update webauthn credential: %w", err)
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return mfa.ErrCredentialNotFound
	}
	return nil
}

// ResetCredentials replaces username's password hash and clears every second
// factor in one transaction: the TOTP secret (enrolled or staged, both live in
// the same column), every passkey, and the lockout counters. It bumps
// token_version, so every access and refresh token issued before it stops
// validating. Setup on an existing admin and password recovery both use it:
// whoever proved control of the host gets the password and must enrol their
// factors again, never inherit someone else's (owner decision 2026-11-28).
func (db *DB) ResetCredentials(ctx context.Context, username, passwordHash string) error {
	return db.resetCredentials(ctx, username, passwordHash, false)
}

// ClaimAdmin is ResetCredentials for first-run setup over a kept database. The
// operator chooses the admin's name, which may be an existing operator,
// viewer or deactivated account; whoever claims the install must come out an
// active admin, so the same transaction also sets the role and reactivates.
func (db *DB) ClaimAdmin(ctx context.Context, username, passwordHash string) error {
	return db.resetCredentials(ctx, username, passwordHash, true)
}

func (db *DB) resetCredentials(ctx context.Context, username, passwordHash string, claim bool) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.closed {
		return errors.New("database is closed")
	}

	tx, err := db.writeConn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("reset credentials: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var userID int64
	scanErr := tx.QueryRowContext(ctx, `SELECT id FROM users WHERE username = ?`, username).Scan(&userID)
	if errors.Is(scanErr, sql.ErrNoRows) {
		return users.ErrUserNotFound
	}
	if scanErr != nil {
		return fmt.Errorf("reset credentials: look up user: %w", scanErr)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if _, err = tx.ExecContext(ctx, `
		UPDATE users
		SET password_hash = ?, totp_secret = NULL, totp_enabled = 0,
		    failed_attempts = 0, locked_until = NULL,
		    token_version = token_version + 1, updated_at = ?
		WHERE id = ?
	`, passwordHash, now, userID); err != nil {
		return fmt.Errorf("reset credentials: update user: %w", err)
	}
	if claim {
		if _, err = tx.ExecContext(ctx, `UPDATE users SET role = ?, is_active = 1 WHERE id = ?`,
			roles.Admin, userID); err != nil {
			return fmt.Errorf("reset credentials: make admin: %w", err)
		}
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM webauthn_credentials WHERE user_id = ?`, userID); err != nil {
		return fmt.Errorf("reset credentials: delete passkeys: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("reset credentials: commit: %w", err)
	}
	delete(db.unsaved, username)
	db.endSessions(username)
	return nil
}

// RenameWebAuthnCredential relabels one of userID's credentials, or returns
// mfa.ErrCredentialNotFound when userID has no credential with that ID.
func (db *DB) RenameWebAuthnCredential(ctx context.Context, userID int64, credentialID []byte, name string) error {
	return db.changeOwnWebAuthnCredential(ctx, "rename", `
		UPDATE webauthn_credentials SET name = ? WHERE user_id = ? AND credential_id = ?
	`, name, userID, credentialID)
}

// DeleteWebAuthnCredential removes one of userID's credentials, or returns
// mfa.ErrCredentialNotFound when userID has no credential with that ID.
func (db *DB) DeleteWebAuthnCredential(ctx context.Context, userID int64, credentialID []byte) error {
	return db.changeOwnWebAuthnCredential(ctx, "delete", `
		DELETE FROM webauthn_credentials WHERE user_id = ? AND credential_id = ?
	`, userID, credentialID)
}

// changeOwnWebAuthnCredential runs a write that names one credential of one
// user and reports a write that matched no row as not found.
func (db *DB) changeOwnWebAuthnCredential(ctx context.Context, op, query string, args ...any) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.closed {
		return errors.New("database is closed")
	}
	res, err := db.writeConn.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("%s webauthn credential: %w", op, err)
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return mfa.ErrCredentialNotFound
	}
	return nil
}
