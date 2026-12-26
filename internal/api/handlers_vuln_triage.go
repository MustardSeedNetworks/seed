package api

// Vulnerability triage (S6-2, #899): the persisted findings, an operator's
// status decision on one, and the finding's remediation history.
//
//   GET  /api/v1/security/vulnerabilities/findings              list
//   POST /api/v1/security/vulnerabilities/findings/{id}/status  triage
//   GET  /api/v1/security/vulnerabilities/findings/{id}/history trail
//
// /results is the live view of the last scan pass, enriched from the CVE
// feed and held in memory; these routes serve device_vulnerabilities, the
// record reports and the export read, which is where a decision has to land.
// Triage is an operator write, gated like the scanner settings: by role, not
// by tier, so findings from an earlier Pro scan can still be handled.

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/security/vulntriage"
)

const (
	vulnFindingsPath = APIVersionPrefix + "/security/vulnerabilities/findings"

	vulnFindingsDefaultLimit = 100
	vulnFindingsMaxLimit     = 1000
)

// VulnFindingResponse is one persisted finding.
type VulnFindingResponse struct {
	ID                int64      `json:"id"`
	DeviceID          string     `json:"deviceId"`
	DeviceIP          string     `json:"deviceIp"`
	Hostname          string     `json:"hostname,omitempty"`
	CVEID             string     `json:"cveId"`
	Severity          string     `json:"severity"`
	Score             float64    `json:"score"`
	Description       string     `json:"description,omitempty"`
	AffectedComponent string     `json:"affectedComponent,omitempty"`
	AffectedVersion   string     `json:"affectedVersion,omitempty"`
	Status            string     `json:"status"`
	DetectedAt        time.Time  `json:"detectedAt"`
	ResolvedAt        *time.Time `json:"resolvedAt,omitempty"`
	// MovedTo is the MAC address of the device's other record, on which a finding
	// that is resolved here is tracked now.
	MovedTo string `json:"movedTo,omitempty"`
}

// VulnFindingsResponse is one page of the finding list.
type VulnFindingsResponse struct {
	Count    int                   `json:"count"`
	Findings []VulnFindingResponse `json:"findings"`
}

// VulnStatusChangeResponse is one entry of a finding's history. An empty
// actor is the scanner.
type VulnStatusChangeResponse struct {
	From      string    `json:"from"`
	To        string    `json:"to"`
	Actor     string    `json:"actor,omitempty"`
	Reason    string    `json:"reason,omitempty"`
	ChangedAt time.Time `json:"changedAt"`
	MovedTo   string    `json:"movedTo,omitempty"`
}

// VulnFindingStatusResponse acknowledges a triage decision.
type VulnFindingStatusResponse struct {
	ID     int64  `json:"id"`
	Status string `json:"status"`
}

// VulnFindingHistoryResponse is a finding's status changes, oldest first.
type VulnFindingHistoryResponse struct {
	ID      int64                      `json:"id"`
	History []VulnStatusChangeResponse `json:"history"`
}

// VulnFindingStatusRequest is the triage body. A reason is required to
// ignore a finding.
type VulnFindingStatusRequest struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

// handleVulnFindings serves GET /api/v1/security/vulnerabilities/findings.
// Filters: status, device_ip, limit, offset.
func (s *Server) handleVulnFindings(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	if s.persistence() == nil {
		writeErr(
			w,
			r,
			localErr(r, apierr.Unavailable, "errors.vulnerability.storeUnavailable", "errors.service.notAvailableHint"),
		)
		return
	}

	q := r.URL.Query()
	opts := vulntriage.ListOptions{
		DeviceIP: q.Get("device_ip"),
		Limit:    vulnFindingsDefaultLimit,
	}
	if status := q.Get("status"); status != "" {
		opts.Status = vulntriage.Status(status)
		if !opts.Status.Valid() {
			writeErr(
				w,
				r,
				localErr(
					r,
					apierr.InvalidInput,
					"errors.vulnerability.invalidStatus",
					"errors.vulnerability.invalidStatusHint",
				).WithField("status"),
			)
			return
		}
	}
	var ok bool
	if opts.Limit, ok = vulnQueryInt(q.Get("limit"), vulnFindingsDefaultLimit, 1, vulnFindingsMaxLimit); !ok {
		writeErr(
			w,
			r,
			localErr(
				r,
				apierr.InvalidInput,
				"errors.vulnerability.invalidPaging",
				"errors.vulnerability.invalidPagingHint",
			).WithField("limit"),
		)
		return
	}
	if opts.Offset, ok = vulnQueryInt(q.Get("offset"), 0, 0, -1); !ok {
		writeErr(
			w,
			r,
			localErr(
				r,
				apierr.InvalidInput,
				"errors.vulnerability.invalidPaging",
				"errors.vulnerability.invalidPagingHint",
			).WithField("offset"),
		)
		return
	}

	findings, err := s.vulnTriage.List(r.Context(), opts)
	if err != nil {
		writeErr(w, r, internalErr(r, err, "errors.vulnerability.readFailed"))
		return
	}
	out := make([]VulnFindingResponse, 0, len(findings))
	for i := range findings {
		f := &findings[i]
		out = append(out, VulnFindingResponse{
			ID: f.ID, DeviceID: f.DeviceID, DeviceIP: f.DeviceIP, Hostname: f.Hostname,
			CVEID: f.CVEID, Severity: f.Severity, Score: f.CVSSScore,
			Description: f.Description, AffectedComponent: f.AffectedComponent,
			AffectedVersion: f.AffectedVersion, Status: string(f.Status),
			DetectedAt: f.DetectedAt, ResolvedAt: f.ResolvedAt, MovedTo: f.MovedTo,
		})
	}
	apierr.WriteJSON(w, r, logger, http.StatusOK, VulnFindingsResponse{Count: len(out), Findings: out})
}

// vulnFindingID reads the {findingId} path value. A malformed id names no
// finding, and the store must be there to look it up.
func (s *Server) vulnFindingID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("findingId"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(
			w,
			r,
			localErr(
				r,
				apierr.NotFound,
				"errors.vulnerability.findingNotFound",
				"errors.vulnerability.findingNotFoundHint",
			),
		)
		return 0, false
	}
	if s.persistence() == nil {
		writeErr(
			w,
			r,
			localErr(r, apierr.Unavailable, "errors.vulnerability.storeUnavailable", "errors.service.notAvailableHint"),
		)
		return 0, false
	}
	return id, true
}

// handleVulnFindingStatus serves POST
// /api/v1/security/vulnerabilities/findings/{findingId}/status.
func (s *Server) handleVulnFindingStatus(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	id, ok := s.vulnFindingID(w, r)
	if !ok {
		return
	}
	var req VulnFindingStatusRequest
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON, logger, localizer) {
		return
	}
	actor := s.usernameFromRequest(r)
	err := s.vulnTriage.SetStatus(r.Context(), id,
		vulntriage.Status(req.Status), actor, strings.TrimSpace(req.Reason))
	switch {
	case err == nil:
		logger.InfoContext(r.Context(), "vulnerability finding triaged",
			"event", "vuln.status", "id", id, "status", req.Status, "actor", actor)
		apierr.WriteJSON(w, r, logger, http.StatusOK, VulnFindingStatusResponse{ID: id, Status: req.Status})
	case errors.Is(err, vulntriage.ErrInvalidStatus):
		writeErr(
			w,
			r,
			localErr(
				r,
				apierr.InvalidInput,
				"errors.vulnerability.invalidStatus",
				"errors.vulnerability.invalidStatusHint",
			).WithField("status"),
		)
	case errors.Is(err, vulntriage.ErrReasonTooLong):
		writeErr(
			w,
			r,
			localErr(
				r,
				apierr.InvalidInput,
				"errors.vulnerability.reasonTooLong",
				"errors.vulnerability.reasonTooLongHint",
			).WithField("reason"),
		)
	case errors.Is(err, vulntriage.ErrFindingNotFound):
		writeErr(
			w,
			r,
			localErr(
				r,
				apierr.NotFound,
				"errors.vulnerability.findingNotFound",
				"errors.vulnerability.findingNotFoundHint",
			),
		)
	case errors.Is(err, vulntriage.ErrReasonRequired):
		writeErr(
			w,
			r,
			localErr(
				r,
				apierr.InvalidInput,
				"errors.vulnerability.reasonRequired",
				"errors.vulnerability.reasonRequiredHint",
			).WithField("reason"),
		)
	case errors.Is(err, vulntriage.ErrTransition):
		writeErr(
			w,
			r,
			localErr(
				r,
				apierr.Conflict,
				"errors.vulnerability.transitionRefused",
				"errors.vulnerability.transitionRefusedHint",
			),
		)
	default:
		writeErr(w, r, internalErr(r, err, "errors.vulnerability.writeFailed"))
	}
}

// handleVulnFindingHistory serves GET
// /api/v1/security/vulnerabilities/findings/{findingId}/history.
func (s *Server) handleVulnFindingHistory(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	id, ok := s.vulnFindingID(w, r)
	if !ok {
		return
	}
	changes, err := s.vulnTriage.History(r.Context(), id)
	if errors.Is(err, vulntriage.ErrFindingNotFound) {
		writeErr(
			w,
			r,
			localErr(
				r,
				apierr.NotFound,
				"errors.vulnerability.findingNotFound",
				"errors.vulnerability.findingNotFoundHint",
			),
		)
		return
	}
	if err != nil {
		writeErr(w, r, internalErr(r, err, "errors.vulnerability.readFailed"))
		return
	}
	out := make([]VulnStatusChangeResponse, 0, len(changes))
	for _, c := range changes {
		out = append(out, VulnStatusChangeResponse{
			From: string(c.From), To: string(c.To), Actor: c.Actor,
			Reason: c.Reason, ChangedAt: c.ChangedAt, MovedTo: c.MovedTo,
		})
	}
	apierr.WriteJSON(w, r, logger, http.StatusOK, VulnFindingHistoryResponse{ID: id, History: out})
}

// vulnQueryInt parses an optional integer query value within [lo, hi]; a
// negative hi means no upper bound.
func vulnQueryInt(raw string, def, lo, hi int) (int, bool) {
	if raw == "" {
		return def, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < lo || (hi >= 0 && n > hi) {
		return 0, false
	}
	return n, true
}
