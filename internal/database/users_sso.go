package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/identity/sso"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
)

// ssoPasswordHash is stored for accounts created at sign-in. It is not a
// password record, so no password can match it.
const ssoPasswordHash = "!sso-no-password"

// FindByIdentity returns the account holding the (issuer, subject) identity.
func (db *DB) FindByIdentity(ctx context.Context, issuer, subject string) (*users.User, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	if db.closed {
		return nil, errors.New("database is closed")
	}
	user, err := scanUser(db.readConn.QueryRowContext(ctx,
		`SELECT `+userColumns+` FROM users WHERE oidc_issuer = ? AND external_id = ?`, issuer, subject))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, users.ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("failed to find user by identity: %w", err)
	}
	return user, nil
}

// CreateOIDCUser creates an account for an identity admitted by its groups.
func (db *DB) CreateOIDCUser(ctx context.Context, username, role string, in sso.Identity) (*users.User, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.closed {
		return nil, errors.New("database is closed")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := db.writeConn.ExecContext(ctx, `
		INSERT INTO users (username, password_hash, role, is_active, token_version,
			auth_provider, oidc_issuer, external_id, email, display_name, created_at, updated_at)
		VALUES (?, ?, ?, 1, 1, ?, ?, ?, ?, ?, ?, ?)
	`, username, ssoPasswordHash, role, AuthProviderOIDC, in.Issuer, in.Subject,
		nullString(in.Email), nullString(in.DisplayName), now, now); err != nil {
		if isUniqueConstraintError(err) {
			return nil, sso.ErrIdentityTaken
		}
		return nil, fmt.Errorf("failed to create user: %w", err)
	}
	user, err := scanUser(db.writeConn.QueryRowContext(ctx,
		`SELECT `+userColumns+` FROM users WHERE username = ?`, username))
	if err != nil {
		return nil, fmt.Errorf("failed to read created user: %w", err)
	}
	return user, nil
}

// RefreshProfile stores the email and display name the identity provider
// last reported. They are display only.
func (db *DB) RefreshProfile(ctx context.Context, username, email, displayName string) error {
	return db.execUserUpdate(ctx, username,
		`UPDATE users SET email = ?, display_name = ?, updated_at = ? WHERE username = ?`,
		nullString(email), nullString(displayName))
}

// LinkIdentity attaches an identity to a local account.
func (db *DB) LinkIdentity(ctx context.Context, username, issuer, subject string) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.closed {
		return errors.New("database is closed")
	}
	return db.asCaller(ctx, func(tx *sql.Tx) error {
		var provider string
		err := tx.QueryRowContext(ctx,
			`SELECT auth_provider FROM users WHERE username = ?`, username).Scan(&provider)
		if errors.Is(err, sql.ErrNoRows) {
			return users.ErrUserNotFound
		}
		if err != nil {
			return fmt.Errorf("failed to read user: %w", err)
		}
		if provider != AuthProviderLocal {
			return sso.ErrNotLocal
		}
		now := time.Now().UTC().Format(time.RFC3339)
		if _, err = tx.ExecContext(ctx,
			`UPDATE users SET oidc_issuer = ?, external_id = ?, updated_at = ? WHERE username = ?`,
			issuer, subject, now, username); err != nil {
			if isUniqueConstraintError(err) {
				return sso.ErrIdentityTaken
			}
			return fmt.Errorf("failed to link identity: %w", err)
		}
		return nil
	})
}

// UnlinkIdentity removes a local account's identity.
func (db *DB) UnlinkIdentity(ctx context.Context, username string) error {
	return db.execUserUpdate(
		ctx,
		username,
		`UPDATE users SET oidc_issuer = NULL, external_id = NULL, updated_at = ? WHERE username = ? AND auth_provider = 'local'`,
	)
}

// execUserUpdate runs an UPDATE whose last two parameters are updated_at and
// username, reporting users.ErrUserNotFound when no row matched.
func (db *DB) execUserUpdate(ctx context.Context, username, query string, args ...any) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.closed {
		return errors.New("database is closed")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	return db.asCaller(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, query, append(args, now, username)...)
		if err != nil {
			return fmt.Errorf("failed to update user: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return users.ErrUserNotFound
		}
		return nil
	})
}

// EndIssuerSessions ends the sessions of every account single sign-on created
// under issuer, so each must sign in again and be admitted afresh. Linked
// local accounts keep theirs: their role does not come from the provider.
func (db *DB) EndIssuerSessions(ctx context.Context, issuer string) (int64, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.closed {
		return 0, errors.New("database is closed")
	}
	rows, err := db.writeConn.QueryContext(ctx, `
		UPDATE users SET token_version = token_version + 1, updated_at = ?
		WHERE auth_provider = 'oidc' AND oidc_issuer = ?
		RETURNING username`,
		time.Now().UTC().Format(time.RFC3339), issuer)
	if err != nil {
		return 0, fmt.Errorf("failed to end sessions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var ended []string
	for rows.Next() {
		var username string
		if err = rows.Scan(&username); err != nil {
			return 0, fmt.Errorf("failed to end sessions: %w", err)
		}
		ended = append(ended, username)
	}
	if err = rows.Err(); err != nil {
		return 0, fmt.Errorf("failed to end sessions: %w", err)
	}
	db.endSessions(ended...)
	return int64(len(ended)), nil
}
