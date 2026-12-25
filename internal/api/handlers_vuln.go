package api

//
// This file contains handlers for CVE vulnerability detection and reporting for discovered
// network devices. It integrates with the NVD (National Vulnerability Database) to identify
// known vulnerabilities based on device profiles.
//
// Key features:
//   - Retrieve vulnerability reports for devices
//
// Dependencies:
//   - internal/discovery: Device profile and CVE scanner

import (
	"net/http"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver/route"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/discovery/vuln"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	securitysettings "github.com/MustardSeedNetworks/seed/internal/security/settings"
	"github.com/MustardSeedNetworks/seed/internal/validation"
)

// vulnerabilityRoutes returns the scanner's routes. A scan is the vuln-scan
// job kind, gated at compliance_advanced (Pro, LICENSE_STRATEGY §2); these
// reads stay open so prior scan output remains visible to lower tiers, and
// the writes are gated by role.
func (s *Server) vulnerabilityRoutes() []route.Route {
	op := roles.Operator
	get := []string{http.MethodGet}
	post := []string{http.MethodPost}
	getPut := []string{http.MethodGet, http.MethodPut}
	return []route.Route{
		{
			Path:    APIVersionPrefix + "/security/vulnerabilities/status",
			Handler: s.handleVulnerabilityStatus,
			Methods: get,
			Auth:    true,
		},
		{
			Path:    APIVersionPrefix + "/security/vulnerabilities/results",
			Handler: s.handleVulnerabilityResults,
			Methods: get,
			Auth:    true,
		},
		{
			Path:    APIVersionPrefix + "/security/vulnerabilities/device",
			Handler: s.handleDeviceVulnerabilities,
			Methods: get,
			Auth:    true,
		},
		// Literals, not the vulnFindingsPath consts, so the route-consumer gate
		// sees them.
		{
			Path:    APIVersionPrefix + "/security/vulnerabilities/findings",
			Handler: s.handleVulnFindings,
			Methods: get,
			Auth:    true,
		},
		{
			Path:    APIVersionPrefix + "/security/vulnerabilities/findings/{findingId}/status",
			Handler: s.handleVulnFindingStatus,
			Methods: post,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    APIVersionPrefix + "/security/vulnerabilities/findings/{findingId}/history",
			Handler: s.handleVulnFindingHistory,
			Methods: get,
			Auth:    true,
		},
		{
			Path:    APIVersionPrefix + "/security/vulnerabilities/settings",
			Handler: s.handleVulnerabilitySettings,
			Methods: getPut,
			Scope:   op,
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    APIVersionPrefix + "/security/vulnerabilities/validate-api-key",
			Handler: s.handleNVDAPIKeyValidate,
			Methods: post,
			Auth:    true,
			CSRF:    true,
		},
	}
}

// VulnerabilityStatusResponse is the scanner's state, its result counts and
// the configured severity threshold.
type VulnerabilityStatusResponse struct {
	Enabled        bool              `json:"enabled"`
	Scanning       bool              `json:"scanning"`
	Stats          vuln.ScannerStats `json:"stats"`
	SeverityFilter string            `json:"severityFilter"`
}

// handleVulnerabilityStatus returns scanner status and statistics
// GET /api/vulnerabilities/status (fixes #703).
func (s *Server) handleVulnerabilityStatus(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	if s.vulnScanner() == nil {
		// Not enabled is a state to show, not a failure.
		apierr.WriteJSON(w, r, logger, http.StatusOK, VulnerabilityStatusResponse{Enabled: false})
		return
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, VulnerabilityStatusResponse{
		Enabled:        true,
		Scanning:       s.vulnScanner().IsRunning(),
		Stats:          s.vulnScanner().GetStats(),
		SeverityFilter: s.securitySettings.VulnSeverity(),
	})
}

// VulnerabilityResultsResponse is every scanned device's vulnerabilities.
type VulnerabilityResultsResponse struct {
	Results []*discovery.DeviceVulnerabilities `json:"results"`
	Count   int                                `json:"count"`
}

// handleVulnerabilityResults returns all vulnerability scan results
// GET /api/vulnerabilities/results?severity=high (optional filter) (fixes #703).
func (s *Server) handleVulnerabilityResults(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	if s.vulnScanner() == nil {
		writeErr(
			w,
			r,
			localErr(
				r,
				apierr.Unavailable,
				"errors.vulnerability.scannerNotEnabled",
				"errors.vulnerability.scannerNotEnabledHint",
			),
		)
		return
	}

	results := s.vulnScanner().GetAllVulnerabilities()

	// Optional severity filter
	if severityFilter := r.URL.Query().Get("severity"); severityFilter != "" {
		filtered := make([]*discovery.DeviceVulnerabilities, 0)
		for _, result := range results {
			for i := range result.Vulnerabilities {
				if strings.EqualFold(result.Vulnerabilities[i].Severity, severityFilter) {
					filtered = append(filtered, result)
					break
				}
			}
		}
		results = filtered
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, VulnerabilityResultsResponse{
		Results: results,
		Count:   len(results),
	})
}

// handleDeviceVulnerabilities returns vulnerabilities for a specific device
// GET /api/vulnerabilities/device?ip=x.x.x.x (fixes #703).
func (s *Server) handleDeviceVulnerabilities(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	if s.vulnScanner() == nil {
		writeErr(
			w,
			r,
			localErr(
				r,
				apierr.Unavailable,
				"errors.vulnerability.scannerNotEnabled",
				"errors.vulnerability.scannerNotEnabledHint",
			),
		)
		return
	}

	ip := r.URL.Query().Get("ip")
	if ip == "" {
		writeErr(
			w,
			r,
			apierr.Invalid(
				"ip",
				localizer.T("errors.vulnerability.missingIpParam"),
				localizer.T("errors.vulnerability.invalidIpHint"),
			),
		)
		return
	}

	// Validate IP address
	if !validation.IsValidIP(ip) {
		writeErr(
			w,
			r,
			localErr(
				r,
				apierr.InvalidInput,
				"errors.vulnerability.invalidIp",
				"errors.vulnerability.invalidIpHint",
			).WithField("ip"),
		)
		return
	}

	result := s.vulnScanner().GetDeviceVulnerabilities(ip)
	if result == nil {
		writeErr(w, r, apierr.New(apierr.NotFound, "Seed has no vulnerability results for that device yet.",
			"Run a full discovery scan with vulnerability checks on, then open the device again."))
		return
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, result)
}

// VulnerabilitySettings is the GET body of /security/vulnerabilities/settings.
// The config file keeps its snake_case keys; the wire is camelCase like every
// other route (ADR-0010, seed#2971). The NVD API key never leaves the server:
// HasNVDAPIKey says whether one is stored (seed#3407).
type VulnerabilitySettings struct {
	Enabled           bool   `json:"enabled"`
	CVEDatabase       string `json:"cveDatabase"       jsonschema:"enum=nvd,enum=local"`
	HasNVDAPIKey      bool   `json:"hasNvdApiKey"`
	UpdateInterval    int    `json:"updateInterval"`
	SeverityThreshold string `json:"severityThreshold" jsonschema:"enum=low,enum=medium,enum=high,enum=critical"`
	MaxConcurrent     int    `json:"maxConcurrent"`
	// AutoScan runs a vulnerability scan on each newly discovered device.
	AutoScan bool `json:"autoScan"`
}

// VulnerabilitySettingsUpdate is the PUT body. An empty NVDAPIKey keeps the
// stored key, so a save that never saw the key cannot erase it; removing the
// key takes ClearNVDAPIKey.
type VulnerabilitySettingsUpdate struct {
	Enabled           bool   `json:"enabled"`
	CVEDatabase       string `json:"cveDatabase"              jsonschema:"enum=nvd,enum=local"`
	NVDAPIKey         string `json:"nvdApiKey,omitempty"`
	ClearNVDAPIKey    bool   `json:"clearNvdApiKey,omitempty"`
	UpdateInterval    int    `json:"updateInterval"`
	SeverityThreshold string `json:"severityThreshold"        jsonschema:"enum=low,enum=medium,enum=high,enum=critical"`
	MaxConcurrent     int    `json:"maxConcurrent"`
	AutoScan          bool   `json:"autoScan"`
}

// vulnerabilitySettings is the stored scanner settings with the NVD key masked.
func (s *Server) vulnerabilitySettings() VulnerabilitySettings {
	v := s.securitySettings.Vuln()
	return VulnerabilitySettings{
		Enabled:           v.Enabled,
		CVEDatabase:       v.CVEDatabase,
		HasNVDAPIKey:      v.NVDAPIKey != "",
		UpdateInterval:    v.UpdateInterval,
		SeverityThreshold: v.SeverityThreshold,
		MaxConcurrent:     v.MaxConcurrent,
		AutoScan:          v.AutoScan,
	}
}

// handleVulnerabilitySettings returns or updates vulnerability scanner settings
// GET/PUT /api/vulnerabilities/settings (fixes #703).
func (s *Server) handleVulnerabilitySettings(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	switch r.Method {
	case http.MethodGet:
		apierr.WriteJSON(w, r, logger, http.StatusOK, s.vulnerabilitySettings())

	case http.MethodPut:
		var settings VulnerabilitySettingsUpdate
		if !decodeJSONStrictLocalized(w, r, &settings, MaxBodySizeJSON,
			logger, localizer) {
			return
		}
		if settings.ClearNVDAPIKey && settings.NVDAPIKey != "" {
			writeErr(
				w,
				r,
				apierr.Invalid(
					"apiKey",
					localizer.T("errors.vulnerability.keyAndClear"),
					localizer.T("errors.vulnerability.keyAndClearHint"),
				),
			)
			return
		}

		before, changed := s.vulnerabilitySettings(), s.watchCredentials()
		err := s.securitySettings.UpdateVuln(securitysettings.VulnUpdate(settings))
		if err != nil {
			writeErr(w, r, osErr(r, err, "errors.settings.saveFailed"))
			return
		}
		recordSettingsAudit(
			s,
			r,
			auditVulnerabilitiesUpdated,
			"vulnerabilities",
			before,
			s.vulnerabilitySettings(),
			changed()...,
		)

		apierr.WriteJSON(w, r, logger, http.StatusOK, StatusUpdatedResponse{Status: "updated"})

	default:
		writeMethodNotAllowed(w, r) // fixes #694
	}
}

// NVDAPIKeyValidateRequest represents a request to validate an NVD API key.
type NVDAPIKeyValidateRequest struct {
	APIKey string `json:"apiKey"`
}

// NVDAPIKeyValidateResponse represents the response for NVD API key validation.
type NVDAPIKeyValidateResponse struct {
	Valid       bool   `json:"valid"`
	Message     string `json:"message"`
	RateLimit   int    `json:"rateLimit"`   // Requests per 30 seconds
	ObtainURL   string `json:"obtainUrl"`   // URL to obtain an API key
	HelpMessage string `json:"helpMessage"` // Help text for obtaining a key
}

// handleNVDAPIKeyValidate validates an NVD API key by making a test request
// POST /api/vulnerabilities/validate-api-key.
func (s *Server) handleNVDAPIKeyValidate(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	var req NVDAPIKeyValidateRequest
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON,
		logger, localizer) {
		return
	}

	response := NVDAPIKeyValidateResponse{
		ObtainURL:   "https://nvd.nist.gov/developers/request-an-api-key",
		HelpMessage: "Get a free NVD API key from NIST to increase your rate limit from 10 to 100 requests per 30 seconds.",
	}

	// If no API key provided, return info about how to get one
	if req.APIKey == "" {
		response.Valid = false
		response.Message = "No API key provided. You can use vulnerability scanning without an API key (rate limited to 10 requests per 30 seconds)."
		response.RateLimit = 10
		apierr.WriteJSON(w, r, logger, http.StatusOK, response)
		return
	}

	// Validate the API key by making a test request to NVD
	valid, err := vuln.ValidateNVDAPIKey(r.Context(), req.APIKey)
	if err != nil {
		logger.WarnContext(r.Context(), "NVD API key validation failed", "error", err)
		response.Valid = false
		response.Message = "Failed to validate API key. Please check that the key is correct and try again."
		response.RateLimit = 10
		apierr.WriteJSON(w, r, logger, http.StatusOK, response)
		return
	}

	if valid {
		response.Valid = true
		response.Message = "API key is valid. Rate limit increased to 100 requests per 30 seconds."
		response.RateLimit = 100
	} else {
		response.Valid = false
		response.Message = "API key is invalid. Please check your key or request a new one."
		response.RateLimit = 10
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, response)
}
