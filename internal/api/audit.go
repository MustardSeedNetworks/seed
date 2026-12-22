package api

import (
	"net/http"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// auditResourceSettings is the audit_log resource_type of a settings change.
const auditResourceSettings = "settings"

// auditResourceDevice is the audit_log resource_type of a change to one
// discovered device.
const auditResourceDevice = "device"

// recordSettingsAudit is recordAudit for a settings change.
func (s *Server) recordSettingsAudit(r *http.Request, action, resourceID string, before, after any) {
	s.recordAudit(r, action, auditResourceSettings, resourceID, before, after)
}

// recordAudit writes a change the request made to the audit log (seed#3115).
// before and after must be the masked read views the API
// serves, never the request body. A failed write is logged and does not fail
// the request: the change has already been applied.
func (s *Server) recordAudit(r *http.Request, action, resourceType, resourceID string, before, after any) {
	if s.auditLog == nil {
		return
	}
	ctx := r.Context()
	if err := s.auditLog(ctx, app.AuditRecord{
		Action:       action,
		User:         usernameFromContext(r),
		ResourceType: resourceType,
		ResourceID:   resourceID,
		Before:       before,
		After:        after,
		IPAddress:    s.proxies.ClientIP(r),
		UserAgent:    r.UserAgent(),
	}); err != nil {
		logging.FromContext(ctx).WarnContext(ctx, "audit write failed", "action", action, "error", err)
	}
}
