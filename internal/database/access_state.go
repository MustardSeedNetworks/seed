// SPDX-License-Identifier: BUSL-1.1

package database

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
)

// AccessState is who one database lets in, and with what: its API tokens and
// its accounts with their password, role, second factors and single sign-on
// identity. It holds secrets, so it is never logged.
type AccessState struct {
	validTokens map[string]bool
	accounts    map[accountKey]accessAccount
}

// accountKey names an account by both its ID and its name: an account deleted
// and made again under the same name is a different one.
type accountKey struct {
	id       int64
	username string
}

type accessAccount struct {
	accountKey

	active       bool
	role         string
	passwordHash string
	tokenVersion int64
	totpSecret   string
	totpEnabled  bool
	provider     string
	issuer       sql.NullString
	subject      sql.NullString
	email        sql.NullString
	displayName  sql.NullString
	clientID     string
	createdAt    string
	passkeys     []accessPasskey
}

type accessPasskey struct {
	credentialID []byte
	record       []byte
	name         string
	createdAt    string
	lastUsedAt   sql.NullString
}

// ReadAccessState reads the state from the database at path, which no process
// may have open. It writes nothing beside the file.
func ReadAccessState(ctx context.Context, path string) (*AccessState, error) {
	dsn, cleanup, err := readableDatabase(path)
	if err != nil {
		return nil, fmt.Errorf("read access state: %w", err)
	}
	defer cleanup()
	conn, err := openFile(dsn)
	if err != nil {
		return nil, fmt.Errorf("read access state: %w", err)
	}
	defer func() { _ = conn.Close() }()
	state, err := readAccess(ctx, conn)
	if err != nil {
		return nil, fmt.Errorf("read access state: %w", err)
	}
	return state, nil
}

func readAccess(ctx context.Context, q rowQuerier) (*AccessState, error) {
	state := &AccessState{validTokens: map[string]bool{}, accounts: map[accountKey]accessAccount{}}
	err := eachRow(ctx, q, func(rows *sql.Rows) error {
		var a accessAccount
		var secret sql.NullString
		if err := rows.Scan(&a.id, &a.username, &a.active, &a.role, &a.passwordHash, &a.tokenVersion,
			&secret, &a.totpEnabled, &a.provider, &a.issuer, &a.subject, &a.email, &a.displayName,
			&a.clientID, &a.createdAt); err != nil {
			return err
		}
		a.totpSecret = secret.String
		state.accounts[a.accountKey] = a
		return nil
	}, `SELECT id, username, is_active, role, password_hash, token_version, totp_secret, totp_enabled,
		auth_provider, oidc_issuer, external_id, email, display_name, client_id, created_at FROM users`)
	if err != nil {
		return nil, fmt.Errorf("users: %w", err)
	}
	if err = state.readPasskeys(ctx, q); err != nil {
		return nil, fmt.Errorf("passkeys: %w", err)
	}
	err = eachRow(ctx, q, func(rows *sql.Rows) error {
		var id string
		if scanErr := rows.Scan(&id); scanErr != nil {
			return scanErr
		}
		state.validTokens[id] = true
		return nil
	}, `SELECT id FROM api_tokens WHERE revoked_at IS NULL`)
	if err != nil {
		return nil, fmt.Errorf("API tokens: %w", err)
	}
	return state, nil
}

func (s *AccessState) readPasskeys(ctx context.Context, q rowQuerier) error {
	named, err := hasPasskeyNames(ctx, q)
	if err != nil {
		return err
	}
	name := `''`
	if named {
		name = `c.name`
	}
	return eachRow(ctx, q, func(rows *sql.Rows) error {
		var key accountKey
		var p accessPasskey
		if scanErr := rows.Scan(&key.id, &key.username, &p.credentialID, &p.record, &p.name,
			&p.createdAt, &p.lastUsedAt); scanErr != nil {
			return scanErr
		}
		account := s.accounts[key]
		account.passkeys = append(account.passkeys, p)
		s.accounts[key] = account
		return nil
	}, `SELECT u.id, u.username, c.credential_id, c.record, `+name+`, c.created_at, c.last_used_at
		FROM webauthn_credentials c JOIN users u ON u.id = c.user_id ORDER BY c.id`)
}

// HasTOTPSecret reports whether any account's stored TOTP secret matches.
func (s *AccessState) HasTOTPSecret(match func(stored string) bool) bool {
	for _, a := range s.accounts {
		if a.totpSecret != "" && match(a.totpSecret) {
			return true
		}
	}
	return false
}

// sorted returns the accounts by name, so what is done and reported is stable.
func (s *AccessState) sorted() []accessAccount {
	accounts := make([]accessAccount, 0, len(s.accounts))
	for _, a := range s.accounts {
		accounts = append(accounts, a)
	}
	slices.SortFunc(accounts, func(a, b accessAccount) int {
		if a.username != b.username {
			if a.username < b.username {
				return -1
			}
			return 1
		}
		return int(a.id - b.id)
	})
	return accounts
}
