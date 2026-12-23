package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// auditPageSize is how many audit entries one request returns.
const auditPageSize = 50

// AuditEntryResponse is one audit record. Before and After are the masked
// values the record was written with; one is absent when the change created or
// removed the resource. An empty User is a change made without a session, such
// as recovery from the host.
type AuditEntryResponse struct {
	ID           int64           `json:"id"`
	Timestamp    time.Time       `json:"timestamp"`
	Action       string          `json:"action"`
	User         string          `json:"user,omitempty"`
	ResourceType string          `json:"resourceType,omitempty"`
	ResourceID   string          `json:"resourceId,omitempty"`
	Before       json.RawMessage `json:"before,omitempty"`
	After        json.RawMessage `json:"after,omitempty"`
	IPAddress    string          `json:"ipAddress,omitempty"`
	UserAgent    string          `json:"userAgent,omitempty"`
}

// AuditTrailResponse is a page of audit records, newest first. NextBefore is
// the `before` value for the next older page, absent on the last one.
type AuditTrailResponse struct {
	Entries    []AuditEntryResponse `json:"entries"`
	NextBefore int64                `json:"nextBefore,omitempty"`
}

// handleAuditTrail serves GET /api/v1/audit to an administrator.
func (s *Server) handleAuditTrail(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var before int64
	if raw := r.URL.Query().Get("before"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id < 1 {
			writeErr(w, r, apierr.Invalid("before", "`before` must be the ID of an audit entry.",
				"Use the `nextBefore` value of the page before, or leave it out for the newest entries."))
			return
		}
		before = id
	}
	if s.persistence() == nil {
		writeErr(w, r, errDBNotOpen("The audit log is not available, because the database is not open."))
		return
	}
	// One more than a page says whether there is an older one.
	entries, err := s.auditEntries(r.Context(), before, auditPageSize+1)
	if err != nil {
		writeErr(w, r, internalErrMsg(r, err, "The audit log could not be read."))
		return
	}
	resp := AuditTrailResponse{Entries: make([]AuditEntryResponse, 0, len(entries))}
	if len(entries) > auditPageSize {
		entries = entries[:auditPageSize]
		resp.NextBefore = entries[auditPageSize-1].ID
	}
	for _, e := range entries {
		resp.Entries = append(resp.Entries, AuditEntryResponse{
			ID: e.ID, Timestamp: e.Timestamp, Action: e.Action, User: e.User,
			ResourceType: e.ResourceType, ResourceID: e.ResourceID,
			Before: json.RawMessage(e.Before), After: json.RawMessage(e.After),
			IPAddress: e.IPAddress, UserAgent: e.UserAgent,
		})
	}
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, resp)
}
