// SPDX-License-Identifier: BUSL-1.1

package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/version"
)

const (
	// settingKeyLicenseLastTier holds the edition whose history Seed keeps: the
	// last one it ran on, or the one before a drop until the hold is over.
	settingKeyLicenseLastTier = "license.last_tier"
	// settingKeyLicenseDrop holds the drop to a lower edition, while it holds.
	settingKeyLicenseDrop = "license.drop"

	// HistoryHoldPeriod is how long history outlives a drop to a lower edition.
	HistoryHoldPeriod = 30 * 24 * time.Hour
	// holdConfirmation is how long the clock must agree that the hold is over
	// before anything is deleted, so a clock that jumps ahead can be set right.
	holdConfirmation = 24 * time.Hour
	// newDatabaseAge is how long a database can count as new.
	newDatabaseAge = 24 * time.Hour
)

// HistoryHold is the edition whose limits history is kept by.
type HistoryHold struct {
	Edition license.Tier
	// Until is when a lower edition's limits take over. It is zero when none
	// waits to: the edition is the granted one, or the license is unknown.
	Until time.Time
}

// licenseDrop is a drop to a lower edition, as stored.
type licenseDrop struct {
	To license.Tier `json:"to"`
	At time.Time    `json:"at"`
	// ClockBehind is set while At is not the clock's own date, because the clock
	// was behind what Seed already held. The hold starts once it has caught up.
	ClockBehind bool `json:"clockBehind,omitempty"`
	// OverSince is when the hold was first seen to be over.
	OverSince time.Time `json:"overSince,omitzero"`
	// Reported is set once a start has told the operator.
	Reported bool `json:"reported,omitempty"`
}

// LicenseHistory decides by which edition's limits history is purged. A purge
// cannot be undone and a license can be put back, so a lower edition's limits
// wait for [HistoryHoldPeriod], and a license that could not be read never
// shortens them (seed#4497). With no edition stored, as after an update from a
// release that stored none or the restore of an old backup, the history may be
// Pro's, whatever the license says. Only a new database has none.
type LicenseHistory struct {
	db  func() *database.DB
	now func() time.Time

	mu      sync.Mutex
	current HistoryHold
}

// NewLicenseHistory returns the hold stored in p, on the clock now.
func NewLicenseHistory(p *Persistence, now func() time.Time) *LicenseHistory {
	return &LicenseHistory{db: p.handle, now: now}
}

// Current is the hold as of the last check. A server without a database has no
// history and a nil h.
func (h *LicenseHistory) Current() HistoryHold {
	if h == nil {
		return HistoryHold{}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.current
}

// Check returns the hold for the edition the license grants now. known is false
// when the license could not be read, and granted then says nothing. On an error
// the hold is the highest edition's, which deletes nothing another would keep.
func (h *LicenseHistory) Check(ctx context.Context, granted license.Tier, known bool) (HistoryHold, error) {
	hold, _, err := h.check(ctx, granted, known, false)
	return hold, err
}

// CheckAtStart is Check for a start of Seed. It also reports whether to tell the
// operator that this start is on a lower edition than the one before: once for
// each drop, and at every start while the license cannot be read.
func (h *LicenseHistory) CheckAtStart(
	ctx context.Context, granted license.Tier, known bool,
) (HistoryHold, bool, error) {
	return h.check(ctx, granted, known, true)
}

func (h *LicenseHistory) check(
	ctx context.Context, granted license.Tier, known, starting bool,
) (HistoryHold, bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	hold, report, err := h.resolve(ctx, granted, known, starting)
	if err != nil {
		hold, report = HistoryHold{Edition: license.TierPro}, false
	}
	h.current = hold
	return hold, report, err
}

func (h *LicenseHistory) resolve(
	ctx context.Context, granted license.Tier, known, starting bool,
) (HistoryHold, bool, error) {
	kept, stored, err := h.keptEdition(ctx, granted, known)
	if err != nil {
		return HistoryHold{}, false, err
	}
	if !known {
		return HistoryHold{Edition: kept}, stored && kept > granted, nil
	}
	if granted >= kept {
		return HistoryHold{Edition: granted}, false, h.settle(ctx, granted)
	}

	before, err := h.drop(ctx)
	if err != nil {
		return HistoryHold{}, false, err
	}
	var newest time.Time
	if before.opens(granted) {
		if newest, err = h.newestDate(ctx, before.At); err != nil {
			return HistoryHold{}, false, err
		}
	}
	drop, until := before.next(granted, h.now().UTC(), newest)
	if !stored && before.At.IsZero() {
		drop.Reported = true // no earlier run is known to have been higher
	}
	if until.IsZero() {
		return HistoryHold{Edition: granted}, false, h.settle(ctx, granted)
	}
	report := starting && !drop.Reported
	drop.Reported = drop.Reported || starting
	if drop != before {
		if err = h.setDrop(ctx, drop); err != nil {
			return HistoryHold{}, false, err
		}
	}
	return HistoryHold{Edition: kept, Until: until}, report, nil
}

// keptEdition is the edition whose history Seed has kept so far, and whether that
// is known rather than assumed. A new database has none, so it takes the edition
// its license grants, if that can be read.
func (h *LicenseHistory) keptEdition(
	ctx context.Context, granted license.Tier, known bool,
) (license.Tier, bool, error) {
	kept, stored, err := h.lastEdition(ctx)
	if err != nil || stored {
		return kept, stored, err
	}
	isNew, err := h.takeNewMark(ctx)
	if err != nil {
		return 0, false, err
	}
	if isNew && known {
		return granted, true, nil
	}
	return license.TierPro, false, nil
}

// takeNewMark reports whether the database is new, once: what Seed records from
// here on may be Pro's. Stopping before the edition is stored then leaves a
// database that counts as Pro's. So does a mark that is not from the last day: a
// release that does not know it may have recorded history since.
func (h *LicenseHistory) takeNewMark(ctx context.Context) (bool, error) {
	mark, err := h.settings().Get(ctx, database.SettingKeyNewDatabase)
	if errors.Is(err, database.ErrSettingNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read whether the database is new: %w", err)
	}
	if err = h.settings().Delete(ctx, database.SettingKeyNewDatabase); err != nil {
		return false, fmt.Errorf("record that the database is in use: %w", err)
	}
	age := h.now().Sub(mark.UpdatedAt)
	return age >= 0 && age <= newDatabaseAge, nil
}

// opens reports whether a drop to granted starts a hold of its own.
func (d licenseDrop) opens(granted license.Tier) bool { return d.At.IsZero() || granted < d.To }

// next is the drop as of now, and when its hold ends: the zero time once it has.
// newest is the latest date Seed holds, for a drop that opens a hold. A computer
// without a battery starts with an old clock, and a hold dated by it would be
// over as soon as the clock was set.
func (d licenseDrop) next(granted license.Tier, now, newest time.Time) (licenseDrop, time.Time) {
	if d.opens(granted) {
		d = licenseDrop{At: now}
		if newest.After(now) {
			d.At, d.ClockBehind = newest, true
		}
	}
	if d.ClockBehind && now.After(d.At) {
		d.At, d.ClockBehind = now, false
	}
	d.To = granted

	end := d.At.Add(HistoryHoldPeriod)
	switch {
	case now.Before(end):
		d.OverSince = time.Time{}
		return d, end
	case d.OverSince.IsZero() || d.OverSince.After(now):
		d.OverSince = now
	case now.Sub(d.OverSince) >= holdConfirmation:
		return d, time.Time{}
	}
	return d, d.OverSince.Add(holdConfirmation)
}

// newestDate is the latest date the clock is known to have reached: that of an
// earlier drop, of the newest record, or of this build.
func (h *LicenseHistory) newestDate(ctx context.Context, earlier time.Time) (time.Time, error) {
	newest, err := h.db().NewestRecord(ctx)
	if err != nil {
		return time.Time{}, err
	}
	built, err := time.Parse(time.RFC3339, version.GetBuildTime())
	if err != nil {
		built = time.Time{} // a development build has no date
	}
	for _, date := range []time.Time{earlier, built} {
		if date.After(newest) {
			newest = date
		}
	}
	return newest.UTC(), nil
}

func (h *LicenseHistory) settings() *database.SettingsRepository { return h.db().Settings() }

func (h *LicenseHistory) lastEdition(ctx context.Context) (license.Tier, bool, error) {
	stored, err := h.settings().GetValue(ctx, settingKeyLicenseLastTier)
	if err != nil {
		return 0, false, fmt.Errorf("read the last edition: %w", err)
	}
	if stored == "" {
		return 0, false, nil
	}
	value, err := strconv.Atoi(stored)
	if err != nil {
		return 0, false, fmt.Errorf("read the last edition: %w", err)
	}
	tier := license.Tier(value)
	if tier < license.TierFree || tier > license.TierPro {
		return 0, false, fmt.Errorf("read the last edition: %d is none", value)
	}
	return tier, true, nil
}

func (h *LicenseHistory) drop(ctx context.Context) (licenseDrop, error) {
	stored, err := h.settings().GetValue(ctx, settingKeyLicenseDrop)
	if err != nil || stored == "" {
		return licenseDrop{}, err
	}
	var d licenseDrop
	if err = json.Unmarshal([]byte(stored), &d); err != nil {
		return licenseDrop{}, fmt.Errorf("read the drop to a lower edition: %w", err)
	}
	return d, nil
}

func (h *LicenseHistory) setDrop(ctx context.Context, d licenseDrop) error {
	value, err := json.Marshal(d)
	if err != nil {
		return fmt.Errorf("store the drop to a lower edition: %w", err)
	}
	if err = h.settings().Set(ctx, settingKeyLicenseDrop, string(value)); err != nil {
		return fmt.Errorf("store the drop to a lower edition: %w", err)
	}
	return nil
}

// settle ends any hold and keeps history by tier from here on. The drop goes
// first: stopping in between then starts a new hold rather than ending one.
func (h *LicenseHistory) settle(ctx context.Context, tier license.Tier) error {
	err := h.settings().Delete(ctx, settingKeyLicenseDrop)
	if err != nil && !errors.Is(err, database.ErrSettingNotFound) {
		return fmt.Errorf("end the hold on history: %w", err)
	}
	if err = h.settings().Set(ctx, settingKeyLicenseLastTier, strconv.Itoa(int(tier))); err != nil {
		return fmt.Errorf("store this run's edition: %w", err)
	}
	return nil
}
