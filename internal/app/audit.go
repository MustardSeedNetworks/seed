package app

// audit.go writes configuration changes to the database audit log
// (seed#3115), so API handlers record who changed what without importing
// internal/database (ADR-0020).

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/database"
)

// AuditRecord is one change to a setting, user, token or other persistent
// resource. Before and After are the masked read views an operator is
// shown, never the request body, so a secret never reaches the log. Either
// is nil when the resource did not exist on that side of the change.
type AuditRecord struct {
	Action       string
	User         string
	ResourceType string
	ResourceID   string
	Before       any
	After        any
	IPAddress    string
	UserAgent    string
}

// NewAuditLog returns the writer for configuration-change audit records.
// The database is resolved on each call; with none wired the record is
// dropped.
func NewAuditLog(persist func() *Persistence) func(context.Context, AuditRecord) error {
	return func(ctx context.Context, rec AuditRecord) error {
		d := lazyHandle(persist)()
		if d == nil {
			return nil
		}
		before, err := auditJSON(rec.Before)
		if err != nil {
			return fmt.Errorf("encode audit before value: %w", err)
		}
		after, err := auditJSON(rec.After)
		if err != nil {
			return fmt.Errorf("encode audit after value: %w", err)
		}
		return d.RecordAuditLog(ctx, &database.AuditLogEntry{
			Action:       rec.Action,
			User:         rec.User,
			ResourceType: rec.ResourceType,
			ResourceID:   rec.ResourceID,
			OldValueJSON: before,
			NewValueJSON: after,
			IPAddress:    rec.IPAddress,
			UserAgent:    rec.UserAgent,
		})
	}
}

func auditJSON(v any) (string, error) {
	if v == nil {
		return "", nil
	}
	b, err := json.Marshal(v)
	return string(b), err
}

// settingKeyAuditedLicense holds the last licence the audit log knows of.
const settingKeyAuditedLicense = "license.audited"

// LicenseAudit is a licence in the audit log. It never carries the key.
type LicenseAudit struct {
	Tier      string    `json:"tier"`
	Trial     bool      `json:"trial,omitempty"`
	ExpiresAt time.Time `json:"expiresAt,omitzero"`
	// Inactive is why a licence that is present grants nothing.
	Inactive string `json:"inactive,omitempty"`
}

// RecordLicenseChange writes an audit record when current differs from the
// licence recorded last. A key is activated or removed by the CLI on the host
// while the daemon runs on, so the daemon records the change when it next loads
// the licence, with no user to name. An install starts out as free.
func RecordLicenseChange(ctx context.Context, persist func() *Persistence, free, current LicenseAudit) error {
	d := lazyHandle(persist)()
	if d == nil {
		return nil
	}
	freeJSON, err := auditJSON(free)
	if err != nil {
		return fmt.Errorf("encode free licence: %w", err)
	}
	now, err := auditJSON(current)
	if err != nil {
		return fmt.Errorf("encode licence: %w", err)
	}
	last, err := d.Settings().GetWithDefault(ctx, settingKeyAuditedLicense, freeJSON)
	if err != nil {
		return fmt.Errorf("read the last recorded licence: %w", err)
	}
	if last == now {
		return nil
	}
	if err = d.RecordAuditLog(ctx, &database.AuditLogEntry{
		Action: "license.changed", ResourceType: "license", ResourceID: "license",
		OldValueJSON: last, NewValueJSON: now,
	}); err != nil {
		return err
	}
	return d.Settings().Set(ctx, settingKeyAuditedLicense, now)
}
