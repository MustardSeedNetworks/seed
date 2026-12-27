// SPDX-License-Identifier: BUSL-1.1

package database

// Who may use Seed is decided in the database, so an older copy of it holds
// older decisions about accounts and API tokens. KeepAccess applies the current
// ones to the copy before Seed starts on it; wherever the two differ, the
// stricter one stands (ADR-0038).
//
// It works on a file, not on a *DB: the older copy may belong to an older
// release, which must find the schema it left, so nothing here migrates.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
)

// KeepAccessOptions is how [KeepAccess] treats one older copy.
type KeepAccessOptions struct {
	// Actor is who the audit entry names: the command, not a person.
	Actor string
	// DropTokens is for a restore: it removes every API token instead of carrying
	// revocations over, and signs everyone out. Otherwise only the accounts whose
	// settings change are signed out.
	DropTokens bool
	// NoCurrent says a nil current means there is no current database, as on a
	// new machine, rather than one that cannot be read.
	NoCurrent bool
	// TOTPSecret returns the form in which the older database must hold the
	// current secret, given both as they are stored; it returns older itself
	// when the two are the same secret. Nil stores current as it is.
	TOTPSecret func(current, older string) (string, error)
}

// ActiveAccount is an account that can sign in.
type ActiveAccount struct {
	Username     string
	Role         string
	SingleSignOn bool
}

// RoleChange is one account's role before and after.
type RoleChange struct {
	Username string `json:"username"`
	From     string `json:"from"`
	To       string `json:"to"`
}

// AccessChanges is what [KeepAccess] changed in the older copy. The JSON form
// is the audit entry; it names accounts and never holds a secret.
type AccessChanges struct {
	// CurrentUnreadable is true when there was no current state to compare with.
	CurrentUnreadable bool `json:"currentStateUnreadable,omitempty"`
	// TokensRevoked counts the API tokens that worked in the copy and no longer do.
	TokensRevoked      int          `json:"apiTokensRevoked,omitempty"`
	Deactivated        []string     `json:"accountsDeactivated,omitempty"`
	PasswordsKept      []string     `json:"currentPasswordKept,omitempty"`
	RolesLowered       []RoleChange `json:"rolesLowered,omitempty"`
	TwoFactorKept      []string     `json:"currentTwoFactorKept,omitempty"`
	PasskeysRemoved    []string     `json:"passkeysRemoved,omitempty"`
	SignOnLinksRemoved []string     `json:"signOnLinksRemoved,omitempty"`
	// TwoFactorUnreadable names accounts deactivated because their current
	// second factor could not be read, so the copy would have opened without one.
	TwoFactorUnreadable []string `json:"twoFactorUnreadable,omitempty"`
	AdminsCarried       []string `json:"administratorsCarriedOver,omitempty"`

	// TwoFactorNew names the accounts whose authenticator app the copy did not
	// know. An older version may not be able to open its secret.
	TwoFactorNew []string `json:"-"`
	// Active is every account that can sign in now, by name.
	Active []ActiveAccount `json:"-"`
	// AdminErr is why a current administrator could not be carried over.
	AdminErr error `json:"-"`
}

// NoActiveAdmin reports that nobody is left who can administer Seed, which
// takes file recovery to put right.
func (c AccessChanges) NoActiveAdmin() bool {
	return !slices.ContainsFunc(c.Active, func(a ActiveAccount) bool { return a.Role == roles.Admin })
}

func (c AccessChanges) any() bool {
	return c.CurrentUnreadable || c.TokensRevoked > 0 || len(c.Deactivated) > 0 || len(c.PasswordsKept) > 0 ||
		len(c.RolesLowered) > 0 || len(c.TwoFactorKept) > 0 || len(c.PasskeysRemoved) > 0 ||
		len(c.SignOnLinksRemoved) > 0 || len(c.AdminsCarried) > 0
}

// KeepAccess applies current to the older database at path, which no process
// may have open, in one transaction. An API token stays valid and an account
// active only if it is so in current too; an account keeps its current password
// and second factors and the lower of its two roles, and loses passkeys and
// single sign-on links that current no longer has. If that leaves no active
// administrator, the current ones are carried over.
//
// A nil current, for a current database that cannot be read, revokes every API
// token, ends every session and otherwise leaves the accounts as the copy has
// them. Repeating a call changes nothing more in who may sign in.
//
// An account that no longer exists is deactivated, not deleted: with no
// administrator row left, Seed would recreate the config's first one at start.
func KeepAccess(
	ctx context.Context, path string, current *AccessState, opts KeepAccessOptions,
) (AccessChanges, error) {
	k := accessKeeper{opts: opts, now: time.Now().UTC().Format(time.RFC3339)}
	if err := changeHeld(ctx, path, func(tx *sql.Tx) error {
		if err := refuseNewer(ctx, tx); err != nil {
			return err
		}
		k.tx = tx
		return k.run(ctx, current)
	}); err != nil {
		return AccessChanges{}, fmt.Errorf("keep the current access decisions in %s: %w", path, err)
	}
	return k.changes, nil
}

type accessKeeper struct {
	tx      *sql.Tx
	opts    KeepAccessOptions
	now     string
	changes AccessChanges
}

func (k *accessKeeper) run(ctx context.Context, current *AccessState) error {
	k.changes.CurrentUnreadable = current == nil && !k.opts.NoCurrent
	if current != nil {
		older, err := readAccess(ctx, k.tx)
		if err != nil {
			return err
		}
		for _, account := range older.sorted() {
			if err = k.keepAccount(ctx, account, current); err != nil {
				return fmt.Errorf("account %s: %w", account.username, err)
			}
		}
	}
	if current == nil || k.opts.DropTokens {
		if err := k.exec(ctx, `UPDATE users SET token_version = token_version + 1, updated_at = ?
			WHERE is_active = 1`, k.now); err != nil {
			return fmt.Errorf("end the sessions: %w", err)
		}
	}
	if err := k.endTokens(ctx, current); err != nil {
		return fmt.Errorf("API tokens: %w", err)
	}
	if err := k.listActive(ctx); err != nil {
		return err
	}
	if current != nil && k.changes.NoActiveAdmin() {
		if err := k.carryAdmins(ctx, current); err != nil {
			return err
		}
	}
	return k.audit(ctx)
}

// keepAccount brings one account of the older copy in line with current.
func (k *accessKeeper) keepAccount(ctx context.Context, older accessAccount, current *AccessState) error {
	now, known := current.accounts[older.accountKey]
	if !older.active {
		return nil
	}
	secret, secretErr := k.currentSecret(now, older)
	switch {
	case !known, !now.active,
		// The identity is what such an account is; another one is another person.
		older.provider != now.provider, older.provider == "oidc" && older.link() != now.link():
		return k.deactivate(ctx, older)
	case secretErr != nil && !older.totpEnabled:
		k.changes.TwoFactorUnreadable = append(k.changes.TwoFactorUnreadable, older.username)
		return k.deactivate(ctx, older)
	}

	next, changed := older, false
	if older.passwordHash != now.passwordHash {
		next.passwordHash = now.passwordHash
		k.changes.PasswordsKept = append(k.changes.PasswordsKept, older.username)
		changed = true
	}
	if roleRank(now.role) < roleRank(older.role) {
		next.role = now.role
		k.changes.RolesLowered = append(k.changes.RolesLowered,
			RoleChange{Username: older.username, From: older.role, To: now.role})
		changed = true
	}
	if secretErr == nil && (older.totpEnabled != now.totpEnabled || (now.totpEnabled && older.totpSecret != secret)) {
		next.totpEnabled, next.totpSecret = now.totpEnabled, secret
		k.changes.TwoFactorKept = append(k.changes.TwoFactorKept, older.username)
		if now.totpEnabled {
			k.changes.TwoFactorNew = append(k.changes.TwoFactorNew, older.username)
		}
		changed = true
	}
	if older.issuer.Valid && older.link() != now.link() {
		next.issuer, next.subject = sql.NullString{}, sql.NullString{}
		k.changes.SignOnLinksRemoved = append(k.changes.SignOnLinksRemoved, older.username)
		changed = true
	}
	removed, err := k.dropPasskeys(ctx, older, now)
	if err != nil || (!changed && !removed) {
		return err
	}
	next.tokenVersion = max(older.tokenVersion, now.tokenVersion) + 1
	return k.update(ctx, next)
}

func (k *accessKeeper) deactivate(ctx context.Context, a accessAccount) error {
	k.changes.Deactivated = append(k.changes.Deactivated, a.username)
	return k.exec(ctx, `UPDATE users SET is_active = 0, token_version = token_version + 1, updated_at = ?
		WHERE id = ?`, k.now, a.id)
}

// currentSecret is the current TOTP secret in the form the older copy needs,
// or empty when the account has none. A start erased it when TOTP is on without
// one: the older copy then keeps its own, so that undoing an update that failed
// does not lock the account out.
func (k *accessKeeper) currentSecret(now, older accessAccount) (string, error) {
	if now.totpEnabled && now.totpSecret == "" {
		return older.totpSecret, nil
	}
	if !now.totpEnabled || k.opts.TOTPSecret == nil {
		return now.totpSecret, nil
	}
	return k.opts.TOTPSecret(now.totpSecret, older.totpSecret)
}

// dropPasskeys removes the passkeys the current account no longer has.
func (k *accessKeeper) dropPasskeys(ctx context.Context, older, now accessAccount) (bool, error) {
	removed := false
	for _, passkey := range older.passkeys {
		if slices.ContainsFunc(now.passkeys, func(p accessPasskey) bool {
			return bytes.Equal(p.credentialID, passkey.credentialID)
		}) {
			continue
		}
		if err := k.exec(ctx, `DELETE FROM webauthn_credentials WHERE user_id = ? AND credential_id = ?`,
			older.id, passkey.credentialID); err != nil {
			return false, err
		}
		removed = true
	}
	if removed {
		k.changes.PasskeysRemoved = append(k.changes.PasskeysRemoved, older.username)
	}
	return removed, nil
}

// endTokens removes the API tokens, or revokes those current does not have as
// valid, which for a nil current is all of them, and those of inactive accounts.
func (k *accessKeeper) endTokens(ctx context.Context, current *AccessState) error {
	var stale []string
	err := eachRow(ctx, k.tx, func(rows *sql.Rows) error {
		var id string
		var ownerActive bool
		if err := rows.Scan(&id, &ownerActive); err != nil {
			return err
		}
		if k.opts.DropTokens || current == nil || !ownerActive || !current.validTokens[id] {
			stale = append(stale, id)
		}
		return nil
	}, `SELECT t.id, u.is_active FROM api_tokens t JOIN users u ON u.username = t.owner_username
		WHERE t.revoked_at IS NULL`)
	if err != nil {
		return err
	}
	k.changes.TokensRevoked = len(stale)
	if k.opts.DropTokens {
		return k.exec(ctx, `DELETE FROM api_tokens`)
	}
	for _, id := range stale {
		if err = k.exec(ctx, `UPDATE api_tokens SET revoked_at = ? WHERE id = ?`, k.now, id); err != nil {
			return err
		}
	}
	return nil
}

// carryAdmins puts the current active administrators into the older copy. One
// that its schema cannot hold is left out and reported.
func (k *accessKeeper) carryAdmins(ctx context.Context, current *AccessState) error {
	for _, admin := range current.sorted() {
		if !admin.active || admin.role != roles.Admin {
			continue
		}
		if err := k.exec(ctx, `SAVEPOINT carry_admin`); err != nil {
			return err
		}
		if err := k.carryAdmin(ctx, admin); err != nil {
			k.changes.AdminErr = errors.Join(k.changes.AdminErr, fmt.Errorf("%s: %w", admin.username, err))
			if err = k.exec(ctx, `ROLLBACK TO carry_admin`); err != nil {
				return err
			}
		} else {
			k.changes.AdminsCarried = append(k.changes.AdminsCarried, admin.username)
			k.changes.Deactivated = slices.DeleteFunc(k.changes.Deactivated,
				func(name string) bool { return name == admin.username })
		}
		if err := k.exec(ctx, `RELEASE carry_admin`); err != nil {
			return err
		}
	}
	return k.listActive(ctx)
}

func (k *accessKeeper) carryAdmin(ctx context.Context, admin accessAccount) error {
	secret, err := k.currentSecret(admin, accessAccount{})
	if err != nil {
		return fmt.Errorf("two-factor secret: %w", err)
	}
	admin.totpSecret = secret
	knownClient, err := exists(ctx, k.tx, `SELECT 1 FROM clients WHERE id = ?`, admin.clientID)
	if err != nil {
		return err
	}
	if !knownClient {
		admin.clientID = "default"
	}
	id, err := k.adminRow(ctx, admin)
	if err != nil {
		return err
	}
	keepsID := id == admin.id
	admin.id = id
	var copyVersion int64
	if err = k.tx.QueryRowContext(ctx, `SELECT token_version FROM users WHERE id = ?`, id).
		Scan(&copyVersion); err != nil {
		return err
	}
	admin.tokenVersion = max(copyVersion, admin.tokenVersion) + 1
	if err = k.update(ctx, admin); err != nil {
		return err
	}
	if err = k.exec(ctx, `DELETE FROM webauthn_credentials WHERE user_id = ?`, id); err != nil {
		return err
	}
	// A passkey answers to the ID its account had when it was made.
	if !keepsID {
		return nil
	}
	return k.addPasskeys(ctx, admin)
}

// adminRow returns the ID of the row to hold admin: the one with its name, or a
// new one, under its own ID when that is free.
func (k *accessKeeper) adminRow(ctx context.Context, admin accessAccount) (int64, error) {
	var id int64
	err := k.tx.QueryRowContext(ctx, `SELECT id FROM users WHERE username = ?`, admin.username).Scan(&id)
	if !errors.Is(err, sql.ErrNoRows) {
		return id, err
	}
	taken, err := exists(ctx, k.tx, `SELECT 1 FROM users WHERE id = ?`, admin.id)
	if err != nil {
		return 0, err
	}
	newID := sql.NullInt64{Int64: admin.id, Valid: !taken}
	res, err := k.tx.ExecContext(ctx, `
		INSERT INTO users (id, username, password_hash, role, is_active, auth_provider, oidc_issuer, external_id,
			client_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, 0, ?, ?, ?, ?, ?, ?)
	`, newID, admin.username, admin.passwordHash, admin.role, admin.provider, admin.issuer, admin.subject,
		admin.clientID, admin.createdAt, k.now)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (k *accessKeeper) addPasskeys(ctx context.Context, account accessAccount) error {
	named, err := hasPasskeyNames(ctx, k.tx)
	if err != nil {
		return err
	}
	for _, p := range account.passkeys {
		if err = k.exec(
			ctx,
			`INSERT INTO webauthn_credentials (user_id, credential_id, record, created_at, last_used_at)
			VALUES (?, ?, ?, ?, ?)`,
			account.id,
			p.credentialID,
			p.record,
			p.createdAt,
			p.lastUsedAt,
		); err != nil {
			return err
		}
		if named && p.name != "" {
			if err = k.exec(ctx, `UPDATE webauthn_credentials SET name = ? WHERE credential_id = ?`,
				p.name, p.credentialID); err != nil {
				return err
			}
		}
	}
	return nil
}

// update writes what decides access for one account that stays active.
func (k *accessKeeper) update(ctx context.Context, a accessAccount) error {
	return k.exec(ctx, `
		UPDATE users SET is_active = 1, password_hash = ?, role = ?, totp_secret = ?, totp_enabled = ?,
			auth_provider = ?, oidc_issuer = ?, external_id = ?, email = ?, display_name = ?, client_id = ?,
			token_version = ?, updated_at = ?
		WHERE id = ?
	`, a.passwordHash, a.role, sql.NullString{String: a.totpSecret, Valid: a.totpSecret != ""}, a.totpEnabled,
		a.provider, a.issuer, a.subject, a.email, a.displayName, a.clientID, a.tokenVersion, k.now, a.id)
}

func (k *accessKeeper) listActive(ctx context.Context) error {
	k.changes.Active = nil
	err := eachRow(ctx, k.tx, func(rows *sql.Rows) error {
		var a ActiveAccount
		if err := rows.Scan(&a.Username, &a.Role, &a.SingleSignOn); err != nil {
			return err
		}
		k.changes.Active = append(k.changes.Active, a)
		return nil
	}, `SELECT username, role, external_id IS NOT NULL FROM users WHERE is_active = 1 ORDER BY username`)
	if err != nil {
		return fmt.Errorf("list the active accounts: %w", err)
	}
	return nil
}

// audit records what was kept stricter in the older copy's own audit log.
func (k *accessKeeper) audit(ctx context.Context) error {
	found, err := exists(ctx, k.tx, `SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'audit_log'`)
	if err != nil || !found {
		return err
	}
	if err = k.exec(ctx, fillAuditLog); err != nil {
		return fmt.Errorf("fill the empty columns of the audit log: %w", err)
	}
	if !k.changes.any() {
		return nil
	}
	entry, err := json.Marshal(k.changes)
	if err != nil {
		return err
	}
	return k.record(ctx, "access.current_kept", entry)
}

// fillAuditLog stores empty text where releases 0.306 and 0.307 left NULL: an
// older release cannot read its audit log with a NULL in it.
const fillAuditLog = `UPDATE audit_log SET user = COALESCE(user, ''), resource_type = COALESCE(resource_type, ''),
	resource_id = COALESCE(resource_id, ''), old_value_json = COALESCE(old_value_json, ''),
	new_value_json = COALESCE(new_value_json, ''), ip_address = COALESCE(ip_address, ''),
	user_agent = COALESCE(user_agent, '')
	WHERE user IS NULL OR resource_type IS NULL OR resource_id IS NULL OR old_value_json IS NULL
		OR new_value_json IS NULL OR ip_address IS NULL OR user_agent IS NULL`

func (k *accessKeeper) record(ctx context.Context, action string, changes []byte) error {
	return recordAuditLog(ctx, k.tx.ExecContext, &AuditLogEntry{
		Action: action, User: k.opts.Actor, ResourceType: "user", ResourceID: "all",
		NewValueJSON: string(changes),
	})
}

func (k *accessKeeper) exec(ctx context.Context, query string, args ...any) error {
	_, err := k.tx.ExecContext(ctx, query, args...)
	return err
}

type signOnLink struct{ issuer, subject sql.NullString }

func (a accessAccount) link() signOnLink { return signOnLink{a.issuer, a.subject} }

// roleRank orders the roles; one this release does not know ranks lowest.
func roleRank(role string) int {
	return slices.Index([]string{roles.Viewer, roles.Operator, roles.Admin}, role)
}
