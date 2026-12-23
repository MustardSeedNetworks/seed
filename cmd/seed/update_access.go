// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/update"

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
	noticeTwoFactorNew = "These accounts set up an authenticator app after the update, and this version may refuse " +
		"their codes: %s. Such an account needs its two-factor sign-in reset."
)

// updateAccess is what Seed adds to an update that puts an older state back.
type updateAccess struct {
	layout layout
	log    *slog.Logger
	// notice is what an administrator must know after an older state was put
	// back; it is shown with the outcome.
	notice string
}

// extend is Seed's [update.CLI.Extend]. What it returns is saved with the
// outcome, for the Updates page.
func (a *updateAccess) extend(_ context.Context, u *update.Updater) func() error {
	u.AfterRestore, u.BeforeForward = a.keepAccess, a.forwardAccess
	return func() error {
		if a.notice == "" {
			return nil
		}
		return errors.New(a.notice)
	}
}

// keepAccess carries the access decisions made since an update over to the
// older state in prepared, before that goes live (ADR-0038). current is the
// state it replaces, empty when none was kept, and is only read. After a
// rollback that was cut short it runs twice on one copy, the second time with
// the live data directory as current.
//
// It fails, which stops the older release from starting, only when the restored
// database cannot be changed: starting then would let revoked access work again.
func (a *updateAccess) keepAccess(ctx context.Context, current, prepared string) error {
	name := filepath.Base(a.layout.DBPath)
	restored := filepath.Join(prepared, name)
	if exists, err := fileExists(restored); err != nil || !exists {
		return err // Seed had no database yet, so there is no access to keep
	}
	var state *database.AccessState
	if current != "" {
		var err error
		if state, err = database.ReadAccessState(ctx, filepath.Join(current, name)); err != nil {
			a.log.WarnContext(ctx, "the accounts before the rollback could not be read",
				"event", "update.access_unreadable", "error", err)
		}
	}
	if state != nil {
		// Losing entries is no reason to refuse a rollback.
		if added, err := database.CarryAuditLog(ctx, restored, filepath.Join(current, name)); err != nil {
			a.log.WarnContext(ctx, "the audit log since the update could not be kept",
				"event", "update.audit_log_lost", "error", err)
		} else {
			a.log.InfoContext(
				ctx,
				"audit log since the update kept",
				"event",
				"update.audit_log_kept",
				"entries",
				added,
			)
		}
	}
	changes, err := database.KeepAccess(ctx, restored, state, keepOptions())
	if err != nil {
		return err
	}
	a.log.InfoContext(ctx, "current access settings kept", "event", "update.access_kept",
		"api_tokens_revoked", changes.TokensRevoked, "deactivated", changes.Deactivated,
		"roles_lowered", len(changes.RolesLowered),
		"two_factor_kept", changes.TwoFactorKept, "passkeys_removed", changes.PasskeysRemoved,
		"sign_on_links_removed", changes.SignOnLinksRemoved, "administrators_carried", changes.AdminsCarried)
	if changes.CurrentUnreadable {
		a.addNotice(noticeAccessUnreadable)
		a.log.WarnContext(ctx, noticeAccessUnreadable, "event", "update.access_check_needed")
	}
	if len(changes.TwoFactorNew) > 0 {
		a.addNotice(fmt.Sprintf(noticeTwoFactorNew, strings.Join(changes.TwoFactorNew, ", ")))
	}
	if changes.NoActiveAdmin() {
		a.addNotice(noticeNoAdmin)
		a.log.WarnContext(ctx, noticeNoAdmin, "event", "update.no_active_admin", "error", changes.AdminErr)
	}
	return nil
}

func keepOptions() database.KeepAccessOptions {
	return database.KeepAccessOptions{Actor: "seed update"}
}

// forwardAccess takes what was changed while an older release was briefly up
// over to the newer state in prepared, before that goes live again (ADR-0038).
// older is the state the older release ran on, restored the copy the rollback
// had put back. On an error the newer state goes back as it was.
func (a *updateAccess) forwardAccess(ctx context.Context, older, restored, prepared string) error {
	name := filepath.Base(a.layout.DBPath)
	for _, dir := range []string{older, restored, prepared} {
		if exists, err := fileExists(filepath.Join(dir, name)); err != nil || !exists {
			return err // one of the releases had no database, so there is nothing to compare
		}
	}
	if _, err := database.CarryAuditLog(ctx, filepath.Join(prepared, name), filepath.Join(older, name)); err != nil {
		a.log.WarnContext(ctx, "the audit log of the older version could not be kept",
			"event", "update.audit_log_lost", "error", err)
	}
	changes, err := database.ForwardAccess(ctx, filepath.Join(prepared, name), database.ForwardAccessOptions{
		Older: filepath.Join(older, name), Restored: filepath.Join(restored, name), Keep: keepOptions(),
	})
	if err != nil {
		return err
	}
	a.log.InfoContext(ctx, "access changes made while the older version was up are kept",
		"event", "update.access_forwarded", "accounts", changes.Accounts, "api_tokens_revoked", changes.TokensRevoked)
	return nil
}

// addNotice adds a warning once. The step may run more than once for a
// rollback, and a later run does not take back what an earlier one found.
func (a *updateAccess) addNotice(notice string) {
	if !strings.Contains(a.notice, notice) {
		a.notice = joinSentences(a.notice, notice)
	}
}

func joinSentences(first, second string) string {
	return strings.TrimSpace(first + " " + second)
}
