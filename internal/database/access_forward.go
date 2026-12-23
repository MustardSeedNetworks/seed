// SPDX-License-Identifier: BUSL-1.1

package database

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// ForwardAccessOptions names the three databases of a rollback that failed.
type ForwardAccessOptions struct {
	// Older is the database the older release ran on.
	Older string
	// Restored is the copy the rollback put back, as it was before KeepAccess.
	Restored string
	// Keep is what KeepAccess was given for that copy.
	Keep KeepAccessOptions
	// WorkDir takes the working copies. Only the caller can write it.
	WorkDir string
}

// ForwardChanges is what [ForwardAccess] took over. The JSON form is the audit
// entry; it names accounts and never holds a secret.
type ForwardChanges struct {
	Accounts      []string `json:"accounts,omitempty"`
	TokensRevoked int      `json:"apiTokensRevoked,omitempty"`
}

// ForwardAccess takes the access changes made while an older release was up
// over to the newer database at path, which is about to go live again. No
// process may have any of the databases open.
//
// The older database also differs from the newer one in what the update and the
// rollback did to it. So the rollback's own result is worked out again, and only
// what differs from that was changed since. Accounts and API tokens the older
// database never held stay as they are.
func ForwardAccess(ctx context.Context, path string, opts ForwardAccessOptions) (ForwardChanges, error) {
	fail := func(err error) (ForwardChanges, error) {
		return ForwardChanges{}, fmt.Errorf("take access changes over to %s: %w", path, err)
	}
	newer, err := ReadAccessState(ctx, path, opts.WorkDir)
	if err != nil {
		return fail(err)
	}
	older, err := ReadAccessState(ctx, opts.Older, opts.WorkDir)
	if err != nil {
		return fail(err)
	}
	before, err := accessAfterRollback(ctx, newer, opts)
	if err != nil {
		return fail(err)
	}
	conn, err := openFile(fileDSN(path, "mode=rw&_pragma=busy_timeout(5000)&_txlock=immediate"))
	if err != nil {
		return fail(err)
	}
	defer func() { _ = conn.Close() }()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fail(err)
	}
	defer func() { _ = tx.Rollback() }()
	k := accessKeeper{tx: tx, opts: opts.Keep, now: time.Now().UTC().Format(time.RFC3339)}
	changes, err := k.forward(ctx, before, older, newer)
	if err != nil {
		return fail(err)
	}
	if err = tx.Commit(); err != nil {
		return fail(err)
	}
	// The change must be in the main file, since a caller may move that alone.
	if _, err = conn.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		return fail(fmt.Errorf("checkpoint: %w", err))
	}
	if err = conn.Close(); err != nil {
		return fail(err)
	}
	return changes, nil
}

func (k *accessKeeper) forward(ctx context.Context, before, older, newer *AccessState) (ForwardChanges, error) {
	var changes ForwardChanges
	for _, was := range before.sorted() {
		target, known := newer.accounts[was.accountKey]
		if !known {
			continue
		}
		changed, err := k.forwardAccount(ctx, was, older, target)
		if err != nil {
			return changes, fmt.Errorf("account %s: %w", was.username, err)
		}
		if changed {
			changes.Accounts = append(changes.Accounts, was.username)
		}
	}
	for id := range before.validTokens {
		if older.validTokens[id] || !newer.validTokens[id] {
			continue
		}
		if err := k.exec(ctx, `UPDATE api_tokens SET revoked_at = ? WHERE id = ?`, k.now, id); err != nil {
			return changes, fmt.Errorf("API tokens: %w", err)
		}
		changes.TokensRevoked++
	}
	if len(changes.Accounts) == 0 && changes.TokensRevoked == 0 {
		return changes, nil
	}
	entry, err := json.Marshal(changes)
	if err != nil {
		return changes, err
	}
	return changes, k.exec(ctx, `INSERT INTO audit_log
		(action, user, resource_type, resource_id, new_value_json, timestamp)
		VALUES ('access.changes_kept', ?, 'user', 'all', ?, ?)`, k.opts.Actor, string(entry), k.now)
}

// forwardAccount gives target what differs between was and the account in
// older, and reports whether anything does.
func (k *accessKeeper) forwardAccount(
	ctx context.Context, was accessAccount, older *AccessState, target accessAccount,
) (bool, error) {
	now, exists := older.accounts[was.accountKey]
	if !exists {
		now = was
		now.active = false
	}
	if now.active != was.active && !now.active {
		return true, k.deactivate(ctx, target)
	}
	next, changed := target, now.active != was.active
	if now.passwordHash != was.passwordHash {
		next.passwordHash, changed = now.passwordHash, true
	}
	if now.role != was.role {
		next.role, changed = now.role, true
	}
	if now.totpEnabled != was.totpEnabled || now.totpSecret != was.totpSecret {
		next.totpEnabled, next.totpSecret, changed = now.totpEnabled, now.totpSecret, true
	}
	if now.provider != was.provider || now.link() != was.link() {
		next.provider, next.issuer, next.subject, changed = now.provider, now.issuer, now.subject, true
	}
	passkeys, err := k.forwardPasskeys(ctx, was, now, target)
	if err != nil || (!changed && !passkeys) {
		return false, err
	}
	if !target.active && !changed {
		return true, nil // it stays deactivated
	}
	if !target.active && now.active == was.active {
		// Its other settings changed while it was deactivated in both.
		return true, k.updateInactive(ctx, next)
	}
	next.tokenVersion = target.tokenVersion + 1
	return true, k.update(ctx, next)
}

// updateInactive is update for an account that stays deactivated.
func (k *accessKeeper) updateInactive(ctx context.Context, a accessAccount) error {
	if err := k.update(ctx, a); err != nil {
		return err
	}
	return k.exec(ctx, `UPDATE users SET is_active = 0 WHERE id = ?`, a.id)
}

func (k *accessKeeper) forwardPasskeys(ctx context.Context, was, now, target accessAccount) (bool, error) {
	holds := func(a accessAccount, p accessPasskey) bool {
		return slices.ContainsFunc(a.passkeys, func(q accessPasskey) bool {
			return string(q.credentialID) == string(p.credentialID)
		})
	}
	changed := false
	for _, p := range was.passkeys {
		if holds(now, p) || !holds(target, p) {
			continue
		}
		if err := k.exec(ctx, `DELETE FROM webauthn_credentials WHERE user_id = ? AND credential_id = ?`,
			target.id, p.credentialID); err != nil {
			return false, err
		}
		changed = true
	}
	added := accessAccount{accountKey: target.accountKey}
	for _, p := range now.passkeys {
		if !holds(was, p) && !holds(target, p) {
			added.passkeys = append(added.passkeys, p)
		}
	}
	if len(added.passkeys) == 0 {
		return changed, nil
	}
	return true, k.addPasskeys(ctx, added)
}

// accessAfterRollback is who the older release let in when it came up: the
// restored copy after KeepAccess. It works on a copy of the tables that decide
// access, in a private directory under WorkDir, since restored itself must not
// change and may be large.
func accessAfterRollback(
	ctx context.Context, newer *AccessState, opts ForwardAccessOptions,
) (*AccessState, error) {
	private, err := os.MkdirTemp(opts.WorkDir, workingCopyPrefix)
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(private) }()
	path := filepath.Join(private, "access.db")
	if err = copyAccessTables(ctx, opts.Restored, path, private); err != nil {
		return nil, fmt.Errorf("copy the restored accounts: %w", err)
	}
	if _, err = KeepAccess(ctx, path, newer, opts.Keep); err != nil {
		return nil, err
	}
	return ReadAccessState(ctx, path, private)
}

func copyAccessTables(ctx context.Context, from, to, workDir string) error {
	source, cleanup, err := readableDatabase(from, workDir)
	if err != nil {
		return err
	}
	defer cleanup()
	conn, err := openFile(fileDSN(to, "mode=rwc&_pragma=foreign_keys(0)"))
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	if _, err = conn.ExecContext(ctx, `ATTACH DATABASE ? AS src`, source); err != nil {
		return err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	objects, err := schemaObjects(ctx, tx)
	if err != nil {
		return err
	}
	if err = copyObjects(ctx, tx, slices.DeleteFunc(objects, func(o schemaObject) bool {
		return o.kind != "table" ||
			!slices.Contains([]string{"clients", "users", "webauthn_credentials", "api_tokens"}, o.name)
	})); err != nil {
		return err
	}
	return tx.Commit()
}
