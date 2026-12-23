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

// EnrolTOTP stores a confirmed TOTP secret and turns TOTP on for the user.
// Callers MUST have verified a code from secret first. It refuses, with
// mfa.ErrTOTPEnrolled, to replace a secret already in use: removing TOTP is
// its own guarded step.
func (db *DB) EnrolTOTP(ctx context.Context, username, secret string) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.closed {
		return errors.New("database is closed")
	}

	now := time.Now().UTC().Format(time.RFC3339)
	res, err := db.writeConn.ExecContext(ctx, `
		UPDATE users
		SET totp_secret = ?, totp_enabled = 1, updated_at = ?
		WHERE username = ? AND totp_enabled = 0
	`, secret, now, username)
	if err != nil {
		return fmt.Errorf("enrol totp: %w", err)
	}
	if rows, _ := res.RowsAffected(); rows > 0 {
		return nil
	}
	var enabled int
	switch scanErr := db.writeConn.QueryRowContext(ctx,
		`SELECT totp_enabled FROM users WHERE username = ?`, username).Scan(&enabled); {
	case errors.Is(scanErr, sql.ErrNoRows):
		return users.ErrUserNotFound
	case scanErr != nil:
		return fmt.Errorf("enrol totp: %w", scanErr)
	default:
		return mfa.ErrTOTPEnrolled
	}
}

// ReplaceTOTP is EnrolTOTP for an account whose stored secret, unusable, can no
// longer be opened. It refuses, with mfa.ErrTOTPEnrolled, when another one has
// been stored since.
func (db *DB) ReplaceTOTP(ctx context.Context, username, unusable, secret string) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.closed {
		return errors.New("database is closed")
	}
	res, err := db.writeConn.ExecContext(ctx, `
		UPDATE users SET totp_secret = ?, updated_at = ?
		WHERE username = ? AND totp_enabled = 1 AND COALESCE(totp_secret, '') = ?
	`, secret, time.Now().UTC().Format(time.RFC3339), username, unusable)
	if err != nil {
		return fmt.Errorf("replace totp: %w", err)
	}
	if rows, _ := res.RowsAffected(); rows == 0 {
		return mfa.ErrTOTPEnrolled
	}
	return nil
}

// ClearTOTPSecrets erases every stored TOTP secret that keep does not accept,
// in one transaction, and returns the accounts that had TOTP on. It stays on for
// them, so their password alone still opens nothing, their sessions end, and the
// audit log records each.
//
// An erased secret no longer signs anyone in here, which is the point: backups,
// copies from before an update and unused pages of this file may still hold it.
func (db *DB) ClearTOTPSecrets(ctx context.Context, keep func(stored string) bool) ([]string, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.closed {
		return nil, errors.New("database is closed")
	}
	// One connection throughout: the setting belongs to it, not to the pool.
	conn, err := db.writeConn.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("clear totp secrets: %w", err)
	}
	defer func() { _ = conn.Close() }()
	if _, err = conn.ExecContext(ctx, "PRAGMA secure_delete = ON"); err != nil {
		return nil, fmt.Errorf("clear totp secrets: %w", err)
	}
	// Back to what open set, even when ctx has ended.
	defer func() { _, _ = conn.ExecContext(context.WithoutCancel(ctx), "PRAGMA secure_delete = FAST") }()

	names, cleared, err := clearTOTPSecretsTx(ctx, conn, keep)
	if err != nil || !cleared {
		return nil, err
	}
	if _, err = conn.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		return nil, fmt.Errorf("clear totp secrets: checkpoint: %w", err)
	}
	return names, nil
}

func clearTOTPSecretsTx(ctx context.Context, conn *sql.Conn, keep func(string) bool) ([]string, bool, error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, fmt.Errorf("clear totp secrets: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var ids []int64
	var names []string
	if err = eachRow(ctx, tx, func(rows *sql.Rows) error {
		var id int64
		var name, secret string
		var enabled bool
		if scanErr := rows.Scan(&id, &name, &secret, &enabled); scanErr != nil {
			return scanErr
		}
		if keep(secret) {
			return nil
		}
		ids = append(ids, id)
		if enabled {
			names = append(names, name)
		}
		return nil
	}, `SELECT id, username, totp_secret, totp_enabled FROM users WHERE totp_secret IS NOT NULL ORDER BY username`); err != nil {
		return nil, false, fmt.Errorf("clear totp secrets: read: %w", err)
	}
	now := time.Now().UTC()
	for _, id := range ids {
		if _, err = tx.ExecContext(ctx, `UPDATE users SET totp_secret = NULL,
			token_version = token_version + totp_enabled, updated_at = ? WHERE id = ?`, now.Format(time.RFC3339), id); err != nil {
			return nil, false, fmt.Errorf("clear totp secrets: %w", err)
		}
	}
	for _, name := range names {
		if err = recordAuditLog(ctx, tx.ExecContext, &AuditLogEntry{
			Action: "auth.mfa.updated", ResourceType: "user", ResourceID: name, Timestamp: now,
			OldValueJSON: `{"totpEnabled":true}`, NewValueJSON: `{"totpEnabled":true,"totpNeedsSetup":true}`,
		}); err != nil {
			return nil, false, fmt.Errorf("clear totp secrets: %w", err)
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, false, fmt.Errorf("clear totp secrets: commit: %w", err)
	}
	return names, len(ids) > 0, nil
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

// GetTOTP returns the secret as stored, sealed by the caller, and whether TOTP
// is enabled for the user.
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
// the same column), every passkey, every API token and the lockout counters. It bumps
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

	now := time.Now().UTC()
	if _, err = tx.ExecContext(ctx, `
		UPDATE users
		SET password_hash = ?, totp_secret = NULL, totp_enabled = 0,
		    failed_attempts = 0, locked_until = NULL,
		    token_version = token_version + 1, updated_at = ?
		WHERE id = ?
	`, passwordHash, now.Format(time.RFC3339), userID); err != nil {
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
	if err = revokeAPITokens(ctx, tx, username, now); err != nil {
		return fmt.Errorf("reset credentials: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("reset credentials: commit: %w", err)
	}
	delete(db.unsaved, username)
	db.endSessions(username)
	return nil
}

// ResetSignIn makes the parts of reset it is asked for in one transaction and
// ends username's sessions. A new password leaves the lockout counters, as
// [DB.UpdateUserPassword] does. It never opens the stored TOTP secret, so it
// also helps an account whose secret cannot be opened. It returns the factors it
// removed.
func (db *DB) ResetSignIn(ctx context.Context, username string, reset mfa.SignInReset) (mfa.Factors, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.closed {
		return mfa.Factors{}, errors.New("database is closed")
	}

	tx, err := db.writeConn.BeginTx(ctx, nil)
	if err != nil {
		return mfa.Factors{}, fmt.Errorf("reset sign-in: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	now := time.Now().UTC()
	var userID int64
	var totpEnabled bool
	err = tx.QueryRowContext(ctx, `
		UPDATE users SET token_version = token_version + 1, updated_at = ?
		WHERE username = ?
		RETURNING id, totp_enabled = 1
	`, now.Format(time.RFC3339), username).Scan(&userID, &totpEnabled)
	if errors.Is(err, sql.ErrNoRows) {
		return mfa.Factors{}, users.ErrUserNotFound
	}
	if err != nil {
		return mfa.Factors{}, fmt.Errorf("reset sign-in: end sessions: %w", err)
	}
	if reset.PasswordHash != "" {
		if _, err = tx.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`,
			reset.PasswordHash, userID); err != nil {
			return mfa.Factors{}, fmt.Errorf("reset sign-in: update password: %w", err)
		}
	}
	if reset.Tokens {
		if err = revokeAPITokens(ctx, tx, username, now); err != nil {
			return mfa.Factors{}, fmt.Errorf("reset sign-in: %w", err)
		}
	}
	var removed mfa.Factors
	if reset.Factors {
		removed.TOTP = totpEnabled
		if removed.Passkeys, err = removeFactors(ctx, tx, userID); err != nil {
			return mfa.Factors{}, fmt.Errorf("reset sign-in: %w", err)
		}
	}
	if err = tx.Commit(); err != nil {
		return mfa.Factors{}, fmt.Errorf("reset sign-in: commit: %w", err)
	}
	db.endSessions(username)
	return removed, nil
}

// removeFactors deletes userID's TOTP secret and passkeys, and returns how many
// passkeys there were.
func removeFactors(ctx context.Context, tx *sql.Tx, userID int64) (int, error) {
	if _, err := tx.ExecContext(ctx, `UPDATE users SET totp_secret = NULL, totp_enabled = 0 WHERE id = ?`,
		userID); err != nil {
		return 0, fmt.Errorf("remove the authenticator app: %w", err)
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM webauthn_credentials WHERE user_id = ?`, userID)
	if err != nil {
		return 0, fmt.Errorf("delete passkeys: %w", err)
	}
	passkeys, _ := res.RowsAffected()
	return int(passkeys), nil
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
