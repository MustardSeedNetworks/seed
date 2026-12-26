package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"regexp"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/reporttext"

	"github.com/MustardSeedNetworks/seed/internal/devicegroups"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/polling"
	"github.com/MustardSeedNetworks/seed/internal/reporting"
)

// reportIDPattern matches the [uuid.New]().String() ids Generate assigns.
//
// r.PathValue is percent-decoded, so without this an id could carry a
// newline and forge log lines. It is also plain input validation: nothing but a
// UUID can name a report.
var reportIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// ReportInfo is a generated report as the API presents it.
//
// Deliberately not reporting.Report: that carries FilePath, an absolute path on
// the server's filesystem. It is useful to the generator and to nobody else, so
// it does not cross the wire.
type ReportInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	Format      string `json:"format"`
	Status      string `json:"status"`
	FileSize    int64  `json:"fileSize,omitempty"`
	CreatedAt   string `json:"createdAt"`
	CompletedAt string `json:"completedAt,omitempty"`
	ExpiresAt   string `json:"expiresAt,omitempty"`
	Error       string `json:"error,omitempty"`
}

// ReportsResponse is the payload of GET /api/v1/reports.
type ReportsResponse struct {
	Reports []ReportInfo `json:"reports"`
}

// GenerateReportRequest is the body of POST /api/v1/reports/generate.
type GenerateReportRequest struct {
	Type   string `json:"type"   validate:"required"`
	Format string `json:"format" validate:"required"`
	// GroupID scopes a capacity or summary report to one of the caller's
	// device groups.
	GroupID string `json:"groupId,omitempty"`
	// Language is the language the report is written in, en or es: that of
	// the user asking for it, because Seed does not store it.
	Language string `json:"language" validate:"required" jsonschema:"enum=en,enum=es"`
}

// reportLanguage reads the language a request asks for a report in. A request
// that names none, or one Seed has no texts in, is refused: it writes the
// refusal and reports false.
func reportLanguage(w http.ResponseWriter, r *http.Request, name string) (reporttext.Language, bool) {
	language, err := reporttext.Parse(name)
	if err != nil {
		refuseReportLanguage(w, r)
		return "", false
	}
	return language, true
}

func refuseReportLanguage(w http.ResponseWriter, r *http.Request) {
	writeErr(w, r, localErr(
		r, apierr.InvalidInput, "errors.reports.languageUnsupported", "errors.reports.languageUnsupportedHint",
	).WithField("language"))
}

func toReportInfo(r *reporting.Report) ReportInfo {
	info := ReportInfo{
		ID:          r.ID,
		Name:        r.Name,
		Type:        string(r.Type),
		Format:      string(r.Format),
		Status:      string(r.Status),
		FileSize:    r.FileSize,
		CreatedAt:   r.CreatedAt.Format(time.RFC3339),
		CompletedAt: "",
		ExpiresAt:   "",
		Error:       r.Error,
	}
	if r.CompletedAt != nil {
		info.CompletedAt = r.CompletedAt.Format(time.RFC3339)
	}
	if r.ExpiresAt != nil {
		info.ExpiresAt = r.ExpiresAt.Format(time.RFC3339)
	}
	return info
}

// reportGenerator resolves the generator, or writes the unavailable response
// and reports false. Reporting is optional at construction (cmd_serve wires it,
// tests often do not), so every handler goes through here.
func (s *Server) reportGenerator(
	w http.ResponseWriter,
	r *http.Request,
) (*reporting.GeneratorService, bool) {
	if s.background == nil || s.background.Reporting == nil {
		writeErr(w, r, localErr(r, apierr.Unavailable, "errors.reports.unavailable", "errors.reports.unavailableHint"))
		return nil, false
	}
	return s.background.Reporting.Generator(), true
}

// handleReports serves GET /api/v1/reports.
func (s *Server) handleReports(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	gen, ok := s.reportGenerator(w, r)
	if !ok {
		return
	}

	reports, err := gen.ListReports(r.Context())
	if err != nil {
		writeErr(w, r, internalErr(r, err, "errors.reports.listFailed"))
		return
	}

	resp := ReportsResponse{Reports: make([]ReportInfo, 0, len(reports))}
	for i := range reports {
		resp.Reports = append(resp.Reports, toReportInfo(&reports[i]))
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, resp)
}

// handleReportGenerate serves POST /api/v1/reports/generate.
//
// Generation is asynchronous: the record is written before Generate returns and
// the content is produced afterwards, so this answers 202 with the pending
// record. Clients re-read the collection rather than holding a request open.
func (s *Server) handleReportGenerate(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	var req GenerateReportRequest
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON, logger, i18n.FromRequest(r)) {
		return
	}

	reportType := reporting.ReportType(req.Type)
	format := reporting.ExportFormat(req.Format)
	if !reporting.IsValidReportType(reportType) || !reporting.IsValidExportFormat(format) {
		writeErr(
			w,
			r,
			localErr(r, apierr.InvalidInput, "errors.reports.invalidRequest", "errors.reports.invalidRequestHint"),
		)
		return
	}
	language, ok := reportLanguage(w, r, req.Language)
	if !ok {
		return
	}
	if req.GroupID != "" && reportType != reporting.ReportTypeCapacity && reportType != reporting.ReportTypeSummary {
		writeErr(
			w,
			r,
			localErr(
				r,
				apierr.InvalidInput,
				"errors.reports.groupUnsupported",
				"errors.reports.groupUnsupportedHint",
			).WithField("groupId"),
		)
		return
	}

	// The route is gated on export_csv_json, which is Starter. The PDF audit
	// report is sold as Pro (audit_pdf), and PDF is a value of `format` rather
	// than a path of its own, so the route gate cannot express it and a Starter
	// licence could generate one (#2327).
	if format == reporting.FormatPDF && !s.hasFeature("audit_pdf") {
		s.sendFeatureGate(w, r, "audit_pdf")

		return
	}

	// Availability is resolved after entitlement so the answer to "may I" does
	// not depend on whether the reporting service happens to be up.
	gen, ok := s.reportGenerator(w, r)
	if !ok {
		return
	}

	params := &reporting.ReportParams{Language: language}
	if req.GroupID != "" {
		group, resolved := s.reportGroup(w, r, req.GroupID)
		if !resolved {
			return
		}
		params.Group = group
	}

	report, err := gen.Generate(r.Context(), reportType, format, params)
	if err != nil {
		writeErr(w, r, internalErr(r, err, "errors.reports.generateFailed"))
		return
	}

	apierr.WriteJSON(w, r, logger, http.StatusAccepted, toReportInfo(report))
}

// reportGroup resolves the caller's device group into the scope a report
// reads, or writes the error and reports false. A group of another client is
// not found, as it is on the device-group routes.
func (s *Server) reportGroup(w http.ResponseWriter, r *http.Request, id string) (*reporting.GroupScope, bool) {
	clientID, ok := s.callerClient(w, r)
	if !ok {
		return nil, false
	}
	g, targets, err := s.deviceGroups.Members(r.Context(), clientID, id)
	if err != nil {
		writeDeviceGroupError(w, r, err)
		return nil, false
	}
	return groupScope(g, targets), true
}

// resolveReportGroup is the scheduler's group read: a scheduled report's
// group, whatever its client, as it stands when the report runs.
func (s *Server) resolveReportGroup(ctx context.Context, id string) (*reporting.GroupScope, error) {
	g, targets, err := s.deviceGroups.Resolve(ctx, id)
	if err != nil {
		return nil, err
	}
	return groupScope(g, targets), nil
}

// groupScope is the part of a resolved device group a report reads.
func groupScope(g devicegroups.Group, targets []polling.Target) *reporting.GroupScope {
	scope := &reporting.GroupScope{ID: g.ID, Name: g.Name, Targets: g.Members}
	for _, t := range targets {
		scope.Addresses = append(scope.Addresses, t.IPAddress)
	}
	return scope
}

// handleReportByID serves GET and DELETE on /api/v1/reports/{reportId}.
func (s *Server) handleReportByID(w http.ResponseWriter, r *http.Request) {
	id, ok := reportPathID(w, r, "reportId", i18n.FromRequest(r).T("errors.reports.invalidID"))
	if !ok {
		return
	}
	gen, ok := s.reportGenerator(w, r)
	if !ok {
		return
	}

	switch r.Method {
	case http.MethodDelete:
		s.deleteReport(w, r, gen, id)
	default:
		s.getReport(w, r, gen, id)
	}
}

// handleReportDownload serves GET /api/v1/reports/{reportId}/download.
func (s *Server) handleReportDownload(w http.ResponseWriter, r *http.Request) {
	id, ok := reportPathID(w, r, "reportId", i18n.FromRequest(r).T("errors.reports.invalidID"))
	if !ok {
		return
	}
	gen, ok := s.reportGenerator(w, r)
	if !ok {
		return
	}
	s.downloadReport(w, r, gen, id)
}

// reportPathID returns the named path wildcard when it is a report or
// schedule id, or writes a 400 with msg and reports false.
func reportPathID(w http.ResponseWriter, r *http.Request, name, msg string) (string, bool) {
	id := r.PathValue(name)
	if !reportIDPattern.MatchString(id) {
		writeErr(w, r, apierr.Invalid(name, msg, i18n.FromRequest(r).T("errors.reports.invalidIDHint")))
		return "", false
	}
	return id, true
}

func (s *Server) getReport(
	w http.ResponseWriter,
	r *http.Request,
	gen *reporting.GeneratorService,
	id string,
) {
	logger := logging.FromContext(r.Context())

	report, err := gen.GetReport(r.Context(), id)
	if err != nil {
		writeErr(w, r, localErr(r, apierr.NotFound, "errors.reports.notFound", "errors.reports.notFoundHint"))
		return
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, toReportInfo(report))
}

func (s *Server) deleteReport(
	w http.ResponseWriter,
	r *http.Request,
	gen *reporting.GeneratorService,
	id string,
) {
	logger := logging.FromContext(r.Context())

	if err := gen.DeleteReport(r.Context(), id); err != nil {
		writeErr(w, r, localErr(r, apierr.NotFound, "errors.reports.notFound", "errors.reports.notFoundHint"))
		return
	}

	// No report_id field: the logging middleware already records r.URL.Path,
	// which is where the id came from.
	logger.InfoContext(r.Context(), "report deleted", "event", "report.deleted")

	w.WriteHeader(http.StatusNoContent)
}

// downloadReport streams the generated file.
func (s *Server) downloadReport(
	w http.ResponseWriter,
	r *http.Request,
	gen *reporting.GeneratorService,
	id string,
) {
	logger := logging.FromContext(r.Context())

	report, err := gen.GetReport(r.Context(), id)
	if err != nil {
		writeErr(w, r, localErr(r, apierr.NotFound, "errors.reports.notFound", "errors.reports.notFoundHint"))
		return
	}

	body, err := gen.DownloadReport(r.Context(), id)
	if err != nil {
		// A report that is still generating has no file yet, which is a
		// different answer from one whose file is missing.
		if report.Status != reporting.StatusComplete {
			writeErr(
				w,
				r,
				localErr(r, apierr.Conflict, "errors.reports.notReady", "errors.reports.notReadyHint").WithCause(err),
			)
			return
		}
		writeErr(
			w,
			r,
			localErr(r, apierr.NotFound, "errors.reports.fileMissing", "errors.reports.fileMissingHint").WithCause(err),
		)
		return
	}
	defer func() { _ = body.Close() }()

	// The filename is built from the report's UUID and format, never from user
	// input, so it is safe to echo back.
	w.Header().Set("Content-Type", reportContentType(report.Format))
	w.Header().Set("Content-Disposition",
		`attachment; filename="`+report.ID+`.`+string(report.Format)+`"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")

	if _, copyErr := io.Copy(w, body); copyErr != nil && !errors.Is(copyErr, http.ErrBodyNotAllowed) {
		// Headers are already out, so there is no error response left to send.
		logger.WarnContext(r.Context(), "report download truncated",
			"event", "report.download.truncated", "error", copyErr)
	}
}

// reportContentType maps a report format to its MIME type.
func reportContentType(format reporting.ExportFormat) string {
	switch format {
	case reporting.FormatPDF:
		return "application/pdf"
	case reporting.FormatHTML:
		return "text/html; charset=utf-8"
	case reporting.FormatCSV:
		return "text/csv; charset=utf-8"
	case reporting.FormatJSON:
		return "application/json"
	case reporting.FormatExcel:
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case reporting.FormatMarkdown:
		return "text/markdown; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}
