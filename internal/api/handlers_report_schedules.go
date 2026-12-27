package api

import (
	"cmp"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/reporttext"

	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/reporting"
)

// ReportScheduleRequest is the body of POST /api/v1/report-schedules and of
// PUT /api/v1/report-schedules/{scheduleId}. A PUT replaces the whole schedule.
//
// Enabled is a pointer so that leaving it out is an error rather than a
// silently disabled schedule.
type ReportScheduleRequest struct {
	Name     string             `json:"name"     validate:"required"`
	Template string             `json:"template" validate:"required"`
	Format   string             `json:"format"   validate:"required"`
	Schedule reporting.Schedule `json:"schedule"`
	Enabled  *bool              `json:"enabled"  validate:"required"`
	// GroupID scopes a capacity or summary schedule to one of the caller's
	// device groups.
	GroupID string `json:"groupId,omitempty"`
	// Language is the language the reports are written in, en or es: that of
	// the user setting the schedule up, because nobody is there to ask when it
	// runs.
	Language string `json:"language" validate:"required" jsonschema:"enum=en,enum=es"`
}

// ReportScheduleInfo is a scheduled report as the API presents it. Times are
// RFC3339; nextRun is when the scheduler will next generate it.
type ReportScheduleInfo struct {
	ID       string             `json:"id"`
	Name     string             `json:"name"`
	Template string             `json:"template"`
	Format   string             `json:"format"`
	Schedule reporting.Schedule `json:"schedule"`
	Enabled  bool               `json:"enabled"`
	GroupID  string             `json:"groupId,omitempty"`
	Language string             `json:"language"          jsonschema:"enum=en,enum=es"`
	LastRun  string             `json:"lastRun,omitempty"`
	// LastOutcome is how the run of lastRun went, left out when nobody noted it.
	LastOutcome *ReportRunOutcome `json:"lastOutcome,omitempty"`
	NextRun     string            `json:"nextRun,omitempty"`
	CreatedAt   string            `json:"createdAt"`
	UpdatedAt   string            `json:"updatedAt"`
}

// ReportRunOutcome is how a scheduled run went.
type ReportRunOutcome struct {
	Result string `json:"result" jsonschema:"enum=running,enum=worked,enum=failed"`
	// Due is when the run should have started; it starts later when Seed was
	// not running then.
	Due string `json:"due,omitempty"`
	// Reason is why a run failed, as a code.
	Reason string `json:"reason,omitempty" jsonschema:"enum=noLanguage,enum=groupUnavailable,enum=tookTooLong,enum=diskFull,enum=notWritable,enum=interrupted,enum=other"`
	// Minutes is the time limit, for tookTooLong. Path is the folder or file
	// that could not be written, for notWritable.
	Minutes float64 `json:"minutes,omitempty"`
	Path    string  `json:"path,omitempty"`
}

// ReportSchedulesResponse is the payload of GET /api/v1/report-schedules.
type ReportSchedulesResponse struct {
	Schedules []ReportScheduleInfo `json:"schedules"`
}

func toReportScheduleInfo(sr *reporting.ScheduledReport) ReportScheduleInfo {
	info := ReportScheduleInfo{
		ID:        sr.ID,
		Name:      sr.Name,
		Template:  sr.Template,
		Format:    string(sr.Format),
		Schedule:  sr.Schedule,
		Enabled:   sr.Enabled,
		GroupID:   sr.GroupID,
		Language:  string(sr.Parameters.Language),
		LastRun:   "",
		NextRun:   "",
		CreatedAt: sr.CreatedAt.Format(time.RFC3339),
		UpdatedAt: sr.UpdatedAt.Format(time.RFC3339),
	}
	if sr.LastRun != nil {
		info.LastRun = sr.LastRun.Format(time.RFC3339)
	}
	if o := sr.Outcome; o != nil {
		info.LastOutcome = &ReportRunOutcome{
			Result: string(o.Result), Reason: string(o.Reason), Minutes: o.Minutes, Path: o.Path,
		}
		if o.Due != nil {
			info.LastOutcome.Due = o.Due.Format(time.RFC3339)
		}
	}
	if sr.NextRun != nil {
		info.NextRun = sr.NextRun.Format(time.RFC3339)
	}
	return info
}

// reportScheduler resolves the scheduler, or writes the unavailable response
// and reports false, for the same reason reportGenerator does.
func (s *Server) reportScheduler(
	w http.ResponseWriter,
	r *http.Request,
) (*reporting.SchedulerService, bool) {
	if s.background == nil || s.background.Reporting == nil {
		writeErr(w, r, localErr(r, apierr.Unavailable, "errors.reports.unavailable", "errors.service.notAvailableHint"))
		return nil, false
	}
	return s.background.Reporting.Scheduler(), true
}

// handleReportSchedules serves GET and POST on /api/v1/report-schedules.
func (s *Server) handleReportSchedules(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	if r.Method == http.MethodPost {
		var req ReportScheduleRequest
		if !decodeScheduleRequest(w, r, &req) || !s.ownGroup(w, r, req.GroupID) {
			return
		}
		sched, ok := s.reportScheduler(w, r)
		if !ok {
			return
		}
		sr := req.toScheduledReport("")
		if err := sched.Create(r.Context(), sr); err != nil {
			s.sendScheduleError(w, r, err)
			return
		}
		logger.InfoContext(r.Context(), "report schedule created",
			"event", "report.schedule.created", "schedule_id", sr.ID)
		apierr.WriteJSON(w, r, logger, http.StatusCreated, toReportScheduleInfo(sr))
		return
	}

	sched, ok := s.reportScheduler(w, r)
	if !ok {
		return
	}
	schedules, err := sched.List(r.Context())
	if err != nil {
		s.sendScheduleError(w, r, err)
		return
	}
	// The scheduler holds a map; order by creation so the list is stable.
	slices.SortFunc(schedules, func(a, b reporting.ScheduledReport) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), strings.Compare(a.ID, b.ID))
	})
	resp := ReportSchedulesResponse{Schedules: make([]ReportScheduleInfo, 0, len(schedules))}
	for i := range schedules {
		resp.Schedules = append(resp.Schedules, toReportScheduleInfo(&schedules[i]))
	}
	apierr.WriteJSON(w, r, logger, http.StatusOK, resp)
}

// handleReportScheduleByID serves GET, PUT and DELETE on
// /api/v1/report-schedules/{scheduleId}.
func (s *Server) handleReportScheduleByID(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	id, ok := reportPathID(w, r, "scheduleId", i18n.FromRequest(r).T("errors.reports.invalidScheduleID"))
	if !ok {
		return
	}

	var req ReportScheduleRequest
	if r.Method == http.MethodPut && (!decodeScheduleRequest(w, r, &req) || !s.ownGroup(w, r, req.GroupID)) {
		return
	}

	sched, ok := s.reportScheduler(w, r)
	if !ok {
		return
	}

	switch r.Method {
	case http.MethodPut:
		sr := req.toScheduledReport(id)
		if err := sched.Update(r.Context(), sr); err != nil {
			s.sendScheduleError(w, r, err)
			return
		}
		logger.InfoContext(r.Context(), "report schedule updated", "event", "report.schedule.updated")
		apierr.WriteJSON(w, r, logger, http.StatusOK, toReportScheduleInfo(sr))
	case http.MethodDelete:
		if err := sched.Delete(r.Context(), id); err != nil {
			s.sendScheduleError(w, r, err)
			return
		}
		logger.InfoContext(r.Context(), "report schedule deleted", "event", "report.schedule.deleted")
		w.WriteHeader(http.StatusNoContent)
	default:
		sr, err := sched.Get(r.Context(), id)
		if err != nil {
			s.sendScheduleError(w, r, err)
			return
		}
		apierr.WriteJSON(w, r, logger, http.StatusOK, toReportScheduleInfo(sr))
	}
}

// decodeScheduleRequest decodes strictly and then enforces the struct tags; the
// scheduler validates the schedule itself.
func decodeScheduleRequest(w http.ResponseWriter, r *http.Request, req *ReportScheduleRequest) bool {
	localizer := i18n.FromRequest(r)
	if !decodeJSONStrictLocalized(w, r, req, MaxBodySizeJSON, logging.FromContext(r.Context()), localizer) ||
		!validateStruct(w, r, req, localizer) {
		return false
	}
	_, ok := reportLanguage(w, r, req.Language)
	return ok
}

func (req *ReportScheduleRequest) toScheduledReport(id string) *reporting.ScheduledReport {
	return &reporting.ScheduledReport{
		ID:       id,
		Name:     req.Name,
		Template: req.Template,
		Format:   reporting.ExportFormat(req.Format),
		Schedule: req.Schedule,
		Enabled:  *req.Enabled,
		GroupID:  req.GroupID,
		Parameters: reporting.ReportParams{
			Language: reporttext.Language(req.Language),
		},
	}
}

// sendScheduleError maps a scheduler error onto the response. A validation
// error carries its reason in details: it is our own text naming the field,
// and the editor needs it to say what to fix.
func (s *Server) sendScheduleError(w http.ResponseWriter, r *http.Request, err error) {
	t := i18n.FromRequest(r)

	switch {
	case errors.Is(err, reporting.ErrInvalidSchedule):
		writeErr(w, r, apierr.New(apierr.InvalidInput, withReason(t, "errors.reports.invalidSchedule", err.Error()),
			t.T("errors.api.correctAndResendHint")))
	case errors.Is(err, reporting.ErrScheduleNotFound):
		writeErr(
			w,
			r,
			localErr(r, apierr.NotFound, "errors.reports.scheduleNotFound", "errors.reports.scheduleNotFoundHint"),
		)
	default:
		writeErr(w, r, internalErr(r, err, "errors.reports.scheduleSaveFailed"))
	}
}
