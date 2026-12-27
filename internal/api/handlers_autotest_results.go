package api

// AutoTest record endpoints (P-E2):
//
//   GET  /api/v1/autotest/results                         list, newest first
//   POST /api/v1/autotest/results/import                  re-import a JSON export
//   GET  /api/v1/autotest/results/{resultId}              fetch one
//   GET  /api/v1/autotest/results/{resultId}/export       ?format=json|csv|pdf[&language=en|es]
//
// Every AutoTest job keeps its run as a record. The JSON export is the record
// itself, so importing it restores the same record, id and labels included, on
// this Seed or another. Export and import are data extraction and sit behind
// export_csv_json (Starter) like the other exports; PDF is audit_pdf (Pro), as
// it is for reports.

import (
	"errors"
	"io"
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/reporttext"

	"github.com/google/uuid"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver/route"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/autotest"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

const autotestResultsPath = APIVersionPrefix + "/autotest/results"

// AutotestResultListResponse is the GET /autotest/results envelope.
type AutotestResultListResponse struct {
	Count   int               `json:"count"`
	Results []autotest.Report `json:"results"`
}

func (s *Server) autotestResultRoutes() []route.Route {
	return []route.Route{
		{
			Path:    APIVersionPrefix + "/autotest/results",
			Handler: s.handleAutotestResults,
			Methods: []string{http.MethodGet},
			Auth:    true,
		},
		{
			Path:    APIVersionPrefix + "/autotest/results/import",
			Handler: s.handleAutotestResultImport,
			Methods: []string{http.MethodPost},
			Feature: "export_csv_json",
			Scope:   roles.Operator,
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    APIVersionPrefix + "/autotest/results/{resultId}",
			Handler: s.handleAutotestResult,
			Methods: []string{http.MethodGet},
			Auth:    true,
		},
		{
			Path:    APIVersionPrefix + "/autotest/results/{resultId}/export",
			Handler: s.handleAutotestResultExport,
			Methods: []string{http.MethodGet},
			Feature: "export_csv_json",
			Auth:    true,
		},
	}
}

func (s *Server) handleAutotestResults(w http.ResponseWriter, r *http.Request) {
	results, err := s.autotestResults.List(r.Context())
	if err != nil {
		writeAutotestResultError(w, r, err)
		return
	}
	if results == nil {
		results = []autotest.Report{}
	}
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK,
		AutotestResultListResponse{Count: len(results), Results: results})
}

func (s *Server) handleAutotestResult(w http.ResponseWriter, r *http.Request) {
	rep, ok := s.autotestResult(w, r)
	if !ok {
		return
	}
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, rep)
}

func (s *Server) handleAutotestResultExport(w http.ResponseWriter, r *http.Request) {
	format := r.URL.Query().Get("format")
	var (
		contentType string
		language    reporttext.Language
	)
	switch format {
	case "json":
		contentType = "application/json"
	case "csv":
		contentType = "text/csv; charset=utf-8"
	case "pdf":
		// The route gate is export_csv_json; a PDF is sold as Pro, and format
		// is a query value the route gate cannot see.
		if !s.hasFeature("audit_pdf") {
			s.sendFeatureGate(w, r, "audit_pdf")
			return
		}
		contentType = "application/pdf"
		switch r.URL.Query().Get("language") {
		case string(reporttext.English):
			language = reporttext.English
		case string(reporttext.Spanish):
			language = reporttext.Spanish
		default:
			refuseReportLanguage(w, r)
			return
		}
	default:
		writeErr(w, r, apierr.New(apierr.InvalidInput, "The export format is not supported",
			"Use `?format=json`, `?format=csv` or `?format=pdf`.").WithField("format"))
		return
	}
	rep, ok := s.autotestResult(w, r)
	if !ok {
		return
	}
	var (
		body []byte
		err  error
	)
	switch format {
	case "csv", "pdf":
		prev, readable := s.retestedRun(w, r, rep)
		if !readable {
			return
		}
		if format == "csv" {
			body, err = autotest.CSV(rep, prev)
		} else {
			body, err = autotest.PDF(rep, prev, language)
		}
	}
	if err != nil {
		writeAutotestResultError(w, r, err)
		return
	}
	// The filename is the record's UUID, validated on the way in, never
	// operator text.
	w.Header().Set("Content-Disposition", `attachment; filename="autotest-`+rep.ID+`.`+format+`"`)
	if format == "json" {
		apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, rep)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if _, writeErr := w.Write(body); writeErr != nil {
		logging.FromContext(r.Context()).WarnContext(r.Context(), "autotest export truncated", "error", writeErr)
	}
}

// retestedRun is the run rep re-tests, for the before and after, or nil where
// there is none: one this Seed does not hold (an imported record's) leaves
// nothing to compare. It writes the error and reports false when the record
// cannot be read.
func (s *Server) retestedRun(w http.ResponseWriter, r *http.Request, rep *autotest.Report) (*autotest.Report, bool) {
	if rep.PreviousID == "" {
		return nil, true
	}
	prev, err := s.autotestResults.Get(r.Context(), rep.PreviousID)
	if errors.Is(err, autotest.ErrNotFound) {
		return nil, true
	}
	if err != nil {
		writeAutotestResultError(w, r, err)
		return nil, false
	}
	return prev, true
}

func (s *Server) handleAutotestResultImport(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBodySizeJSON))
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			writeErr(w, r, apierr.New(apierr.InvalidInput, "The AutoTest export is too large to import",
				"Import one AutoTest JSON export per request; split a larger batch into separate files."))
			return
		}
		writeErr(w, r, apierr.Wrap(err, apierr.InvalidInput, "The AutoTest export could not be read from the request",
			"Send the JSON file as the request body and retry; the upload was probably interrupted."))
		return
	}
	rep, err := autotest.ParseRecord(data)
	if err != nil {
		writeErr(w, r, apierr.New(apierr.InvalidInput, "The file is not an AutoTest JSON export",
			"The file was rejected: "+err.Error()+". Import the unmodified JSON file exported from AutoTest."))
		return
	}
	if err = s.autotestResults.Insert(r.Context(), rep); err != nil {
		writeAutotestResultError(w, r, err)
		return
	}
	w.Header().Set("Location", autotestResultsPath+"/"+rep.ID)
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusCreated, rep)
}

// autotestResult reads the record the path names, writing the error and
// reporting false when there is none.
func (s *Server) autotestResult(w http.ResponseWriter, r *http.Request) (*autotest.Report, bool) {
	id := r.PathValue("resultId")
	if uuid.Validate(id) != nil {
		writeAutotestResultError(w, r, autotest.ErrNotFound)
		return nil, false
	}
	rep, err := s.autotestResults.Get(r.Context(), id)
	if err != nil {
		writeAutotestResultError(w, r, err)
		return nil, false
	}
	return rep, true
}

func writeAutotestResultError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, autotest.ErrNotFound):
		writeErr(w, r, apierr.New(apierr.NotFound, "AutoTest result not found",
			"List the stored results and pick one that exists; it may have been deleted."))
	case errors.Is(err, autotest.ErrExists):
		writeErr(w, r, apierr.New(apierr.Conflict, "This AutoTest result is already stored",
			"Open the stored result, or delete it first and import the file again."))
	case errors.Is(err, autotest.ErrUnavailable):
		writeErr(w, r, errDBNotOpen("AutoTest results are unavailable because the database is not open"))
	default:
		writeErr(w, r, internalErrMsg(r, err, "The AutoTest result request failed"))
	}
}
