// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
)

// The warnings the Updates page shows after an older state was put back. The
// release that shows them may be the older one, so they travel in the update
// status every release already reads.
const (
	noticeAccessUnreadable = "The accounts as they were before this could not be read. Every API token was " +
		"revoked and everyone was signed out. Accounts, passwords and roles are from before the update: " +
		"check each one under Settings > Users, and create new API tokens."
	noticeNoAdmin = "No active administrator is left. Use \"Forgot password?\" on the sign-in page to recover " +
		"the administrator account from this machine."
)

// keepAccess carries the access decisions made since an update over to the
// older state the updater has just put back in dataDir, before Seed starts on
// it (ADR-0038). current is the state it replaced, empty when none was kept. It
// may run again when a rollback resumes.
//
// It fails, which stops the older release from starting, only when the restored
// database cannot be changed: starting then would let revoked access work again.
func (u *updateRun) keepAccess(ctx context.Context, current, dataDir string) error {
	name := filepath.Base(u.layout.DBPath)
	restored := filepath.Join(dataDir, name)
	if exists, err := fileExists(restored); err != nil || !exists {
		return err // Seed had no database yet, so there is no access to keep
	}
	var state *database.AccessState
	if current != "" {
		var err error
		if state, err = database.ReadAccessState(ctx, filepath.Join(current, name)); err != nil {
			u.log.WarnContext(ctx, "the accounts before the rollback could not be read",
				"event", "update.access_unreadable", "error", err)
		}
	}
	if state != nil {
		// Losing entries is no reason to refuse a rollback.
		if added, err := database.CarryAuditLog(ctx, restored, filepath.Join(current, name)); err != nil {
			u.log.WarnContext(ctx, "the audit log since the update could not be kept",
				"event", "update.audit_log_lost", "error", err)
		} else {
			u.log.InfoContext(
				ctx,
				"audit log since the update kept",
				"event",
				"update.audit_log_kept",
				"entries",
				added,
			)
		}
	}
	changes, err := database.KeepAccess(ctx, restored, state, database.KeepAccessOptions{
		Actor:      "seed update",
		TOTPSecret: unsealTOTPSecret(u.layout.credentialKeyPath()),
	})
	if err != nil {
		return err
	}
	u.log.InfoContext(ctx, "current access settings kept", "event", "update.access_kept",
		"api_tokens_revoked", changes.TokensRevoked, "deactivated", changes.Deactivated,
		"roles_lowered", len(changes.RolesLowered),
		"two_factor_kept", changes.TwoFactorKept, "passkeys_removed", changes.PasskeysRemoved,
		"sign_on_links_removed", changes.SignOnLinksRemoved, "administrators_carried", changes.AdminsCarried)
	if changes.CurrentUnreadable {
		u.addNotice(noticeAccessUnreadable)
		u.log.WarnContext(ctx, noticeAccessUnreadable, "event", "update.access_check_needed")
	}
	if changes.NoActiveAdmin() {
		u.addNotice(noticeNoAdmin)
		u.log.WarnContext(ctx, noticeNoAdmin, "event", "update.no_active_admin", "error", changes.AdminErr)
	}
	return nil
}

// addNotice adds a warning once. The step may run more than once for a
// rollback, and a later run does not take back what an earlier one found.
func (u *updateRun) addNotice(notice string) {
	if !strings.Contains(u.notice, notice) {
		u.notice = joinSentences(u.notice, notice)
	}
}

func joinSentences(a, b string) string {
	if a == "" {
		return b
	}
	return a + " " + b
}

// unsealTOTPSecret returns the conversion for a rollback. The older release may
// not know sealed secrets, so a new one is stored in plaintext as it did; a
// release that seals does so at its next start. When the copy already holds
// sealed secrets the release knows them, and the key is the same.
func unsealTOTPSecret(keyPath string) func(current, older string) (string, error) {
	return func(current, older string) (string, error) {
		if !config.IsEncrypted(current) || config.IsEncrypted(older) {
			return current, nil
		}
		return openSecret(keyPath, current)
	}
}
