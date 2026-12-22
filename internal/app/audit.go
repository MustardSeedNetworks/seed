package app

// audit.go writes configuration changes to the database audit log
// (seed#3115), so API handlers record who changed what without importing
// internal/database (ADR-0020).

import (
	"context"
	"encoding/json"
	"fmt"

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
