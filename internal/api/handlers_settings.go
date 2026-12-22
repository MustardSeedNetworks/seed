package api

import (
	"errors"
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/settings/management"
)

// ============================================================================
// Settings Handlers (fixes #544 - split from handlers.go)
// ============================================================================

// handleSettingsDefaults returns all default settings as the single source of truth.
// This eliminates the need for duplicated DEFAULT_* constants in the frontend.
// The defaults are served from the backend's DefaultConfig() function.
func (s *Server) handleSettingsDefaults(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	defaults := config.GetDefaultSettings()
	apierr.WriteJSON(w, r, logger, http.StatusOK, defaults)
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.getSettings(w, r)
	case http.MethodPut:
		s.updateSettings(w, r)
	default:
		writeMethodNotAllowed(w, r) // fixes #694, #699
	}
}

// SettingsResponse is GET /settings: the settings-management read model,
// named for the API.
type SettingsResponse management.Settings

// getSettings serves the mutable application settings. Thin transport (ADR-0020):
// the read model + ETag are assembled by the settings-management service.
func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	settings, etag := s.settingsManagement.Get()
	if !s.callerEditsAlerting(r) {
		settings.Alerts.Webhook.URL = config.WebhookHost(settings.Alerts.Webhook.URL)
	}
	w.Header().Set("ETag", etag)
	apierr.WriteJSON(w, r, logger, http.StatusOK, SettingsResponse(settings))
}

// updateSettings applies a settings update. Thin transport: decode, delegate the
// optimistic-ETag check + apply + persist to the management service, then persist
// to the active profile and emit the fresh token. Typed service errors map to
// HTTP (conflict → 412, validation → 400, store → 500).
func (s *Server) updateSettings(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	ctx := r.Context()
	localizer := i18n.FromRequest(r)
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodySizeJSON)

	var updates map[string]any
	if !decodeJSONStrict(w, r, &updates, MaxBodySizeJSON) {
		return
	}

	before, _ := s.settingsManagement.Get()
	switch err := s.settingsManagement.Update(updates, parseIfMatch(r)); {
	case errors.Is(err, management.ErrConflict):
		writeErr(w, r, localErr(r, apierr.Precondition, "errors.settings.conflict", "errors.settings.conflictHint"))
		return
	case errors.Is(err, management.ErrValidation):
		// The service's reasons name a field and never a value, so they go to
		// the operator rather than only to the log: a setting refused without
		// a reason is indistinguishable from one that was accepted and does
		// nothing, which is the failure #2606 had to make visible elsewhere.
		writeErr(w, r, apierr.New(apierr.InvalidInput, withReason(localizer, "errors.settings.invalid", err.Error()),
			localizer.T("errors.api.correctAndResendHint")).WithCause(err))
		return
	case err != nil:
		writeErr(w, r, osErr(r, err, "errors.settings.saveFailed"))
		return
	}

	// Also persist settings to the active profile (fixes #781). The use-case is a
	// no-op when no database/profile is wired (ADR-0016 phase 3).
	if err := s.settingsStore.SaveToActiveProfile(ctx); err != nil {
		writeErr(w, r, internalErr(r, err, "errors.settings.profileSaveFailed"))
		return
	}

	after, etag := s.settingsManagement.Get()
	s.recordSettingsAudit(r, "config.settings.updated", "general", before, after)

	// Emit the fresh token so the client can chain a subsequent conditional write.
	w.Header().Set("ETag", etag)
	apierr.WriteJSON(w, r, logger, http.StatusOK, StatusUpdatedResponse{Status: "updated"})
}

func (s *Server) handleLinkSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.getLinkSettings(w, r)
	case http.MethodPut:
		s.updateLinkSettings(w, r)
	default:
		writeMethodNotAllowed(w, r)
	}
}

// getLinkSettings returns current link settings via the settings use-case.
func (s *Server) getLinkSettings(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	apierr.WriteJSON(w, r, logger, http.StatusOK, s.settingsManagement.Link())
}

// updateLinkSettings updates link settings in config and saves to active profile.
func (s *Server) updateLinkSettings(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	ctx := r.Context()

	// Limit request body size
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodySizeConfig)

	var updates config.LinkConfig
	if !decodeJSONStrict(w, r, &updates, MaxBodySizeJSON) {
		return
	}

	before := s.settingsManagement.Link()
	// Validate + persist via the settings use-case; an invalid mode is a 400.
	if err := s.settingsManagement.UpdateLink(updates); err != nil {
		if errors.Is(err, management.ErrValidation) {
			writeErr(w, r, apierr.Invalid("mode", "The link mode is not one Seed supports.",
				"Choose auto, or a fixed speed and duplex from the list.").WithCause(err))
			return
		}
		writeErr(w, r, osErr(r, err, "errors.settings.saveFailed"))
		return
	}
	s.recordSettingsAudit(r, "config.link.updated", "link", before, s.settingsManagement.Link())

	// Persist to the active profile (ADR-0016 phase 3; no-op without a db).
	if err := s.settingsStore.SaveToActiveProfile(ctx); err != nil {
		writeErr(w, r, internalErr(r, err, "errors.settings.profileSaveFailed"))
		return
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, StatusUpdatedResponse{Status: "updated"})
}

// ============================================================================
// Cable Test Settings Handlers (fixes #740)
// ============================================================================

// handleCableTestSettings handles GET/PUT for /api/settings/cable.
// Cable test settings control TDR cable diagnostics behavior.
func (s *Server) handleCableTestSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.getCableTestSettings(w, r)
	case http.MethodPut:
		s.updateCableTestSettings(w, r)
	default:
		writeMethodNotAllowed(w, r)
	}
}

// getCableTestSettings returns current cable test settings via the settings use-case.
func (s *Server) getCableTestSettings(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	apierr.WriteJSON(w, r, logger, http.StatusOK, s.settingsManagement.CableTest())
}

// updateCableTestSettings updates cable test settings in config and saves to active profile.
func (s *Server) updateCableTestSettings(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	ctx := r.Context()

	// Limit request body size
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodySizeConfig)

	var updates config.CableTestConfig
	if !decodeJSONStrict(w, r, &updates, MaxBodySizeJSON) {
		return
	}

	before := s.settingsManagement.CableTest()
	// Persist via the settings use-case, then to the active profile.
	if err := s.settingsManagement.UpdateCableTest(updates); err != nil {
		writeErr(w, r, osErr(r, err, "errors.settings.saveFailed"))
		return
	}
	s.recordSettingsAudit(r, "config.cable.updated", "cable", before, s.settingsManagement.CableTest())

	// Persist to the active profile (ADR-0016 phase 3; no-op without a db).
	if err := s.settingsStore.SaveToActiveProfile(ctx); err != nil {
		writeErr(w, r, internalErr(r, err, "errors.settings.profileSaveFailed"))
		return
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, StatusUpdatedResponse{Status: "updated"})
}
