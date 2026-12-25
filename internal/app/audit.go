package app

// audit.go writes configuration changes to the database audit log
// (seed#3115), so API handlers record who changed what without importing
// internal/database (ADR-0020).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
)

// AuditRecord is one change to a setting, user, token or other persistent
// resource. Before and After are the masked read views an operator is
// shown, never the request body, so a secret never reaches the log. Either
// is nil when the resource did not exist on that side of the change. They look
// the same when only a secret changed, so Credentials names those that did.
type AuditRecord struct {
	Action       string
	User         string
	ResourceType string
	ResourceID   string
	Before       any
	After        any
	Credentials  []config.CredentialChange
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
		// A change is recorded even when its list of credentials cannot be.
		after, listErr := withCredentialChanges(after, rec.Credentials)
		return errors.Join(listErr, d.RecordAuditLog(ctx, &database.AuditLogEntry{
			Action:       rec.Action,
			User:         rec.User,
			ResourceType: rec.ResourceType,
			ResourceID:   rec.ResourceID,
			OldValueJSON: before,
			NewValueJSON: after,
			IPAddress:    rec.IPAddress,
			UserAgent:    rec.UserAgent,
		}))
	}
}

// withCredentialChanges adds changes to after, which is an object or "". The
// audit log takes the value of a field named for a credential out, so each field
// is named in a value. With an error, after comes back as it was.
func withCredentialChanges(after string, changes []config.CredentialChange) (string, error) {
	if len(changes) == 0 {
		return after, nil
	}
	added, err := json.Marshal(struct {
		CredentialChanges []config.CredentialChange `json:"credentialChanges"`
	}{changes})
	if err != nil {
		return after, fmt.Errorf("encode the changed credentials: %w", err)
	}
	if after == "" || after == "null" || after == "{}" {
		return string(added), nil
	}
	fields, isObject := strings.CutSuffix(after, "}")
	if !isObject {
		return after, errors.New("the changed credentials are not listed: the value after the change is not an object")
	}
	return fields + "," + string(added[1:]), nil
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

// AuditEntry is one stored audit record. Before and After are the JSON the
// record was written with, empty for a side the change did not have.
type AuditEntry struct {
	ID           int64
	Timestamp    time.Time
	Action       string
	User         string
	ResourceType string
	ResourceID   string
	Before       string
	After        string
	IPAddress    string
	UserAgent    string
}

var errAuditStoreClosed = errors.New("the database is not open")

// NewAuditReader returns the reader of the audit log: up to limit entries,
// newest first, older than beforeID unless it is zero.
func NewAuditReader(
	persist func() *Persistence,
) func(ctx context.Context, beforeID int64, limit int) ([]AuditEntry, error) {
	return func(ctx context.Context, beforeID int64, limit int) ([]AuditEntry, error) {
		d := lazyHandle(persist)()
		if d == nil {
			return nil, errAuditStoreClosed
		}
		rows, err := d.GetAuditLogs(ctx, database.AuditLogOptions{BeforeID: beforeID, Limit: limit})
		if err != nil {
			return nil, err
		}
		out := make([]AuditEntry, 0, len(rows))
		for _, row := range rows {
			out = append(out, AuditEntry{
				ID: row.ID, Timestamp: row.Timestamp, Action: row.Action, User: row.User,
				ResourceType: row.ResourceType, ResourceID: row.ResourceID,
				Before: row.OldValueJSON, After: row.NewValueJSON,
				IPAddress: row.IPAddress, UserAgent: row.UserAgent,
			})
		}
		return out, nil
	}
}
