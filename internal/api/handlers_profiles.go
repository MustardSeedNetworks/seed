package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/profiles/catalog"
)

// ProfileRequest represents a profile create/update request.
type ProfileRequest struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Config      json.RawMessage `json:"config"`
	IsDefault   bool            `json:"isDefault"`
}

// ProfileResponse represents a profile in API responses.
type ProfileResponse struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Config      json.RawMessage `json:"config"`
	IsDefault   bool            `json:"isDefault"`
	CreatedAt   string          `json:"createdAt"`
	UpdatedAt   string          `json:"updatedAt"`
}

// ProfileListResponse represents the list profiles response.
type ProfileListResponse struct {
	Profiles []ProfileResponse `json:"profiles"`
	Total    int               `json:"total"`
}

// ProfileImportRequest represents an import request.
type ProfileImportRequest struct {
	Version   string           `json:"version"`
	Profiles  []ProfileRequest `json:"profiles"`
	Overwrite bool             `json:"overwrite"`
}

// ProfileImportResponse represents an import result.
type ProfileImportResponse struct {
	Created int      `json:"created"`
	Updated int      `json:"updated"`
	Skipped int      `json:"skipped"`
	Errors  []string `json:"errors,omitempty"`
}

// ProfileExportResponse represents an export response.
type ProfileExportResponse struct {
	Version    string            `json:"version"`
	ExportedAt string            `json:"exportedAt"`
	Profiles   []ProfileResponse `json:"profiles"`
}

// ProfileDuplicateRequest optionally names the copy POST
// /profiles/{profileId}/duplicate creates.
type ProfileDuplicateRequest struct {
	Name string `json:"name,omitempty"`
}

// ProfileSwitchRequest names the profile POST /profiles/switch activates.
type ProfileSwitchRequest struct {
	ProfileID string `json:"profileId"`
}

// ProfileSwitchResponse is the profile that is now active.
type ProfileSwitchResponse struct {
	Message string          `json:"message"`
	Profile ProfileResponse `json:"profile"`
}

// profileStoreAvailable answers 503 and reports false when there is no
// profile database to serve the request from.
func (s *Server) profileStoreAvailable(w http.ResponseWriter, r *http.Request) bool {
	if s.profiles.Available() {
		return true
	}
	writeErr(w, r, localErr(r, apierr.Unavailable, "errors.profile.dbNotAvailable", "errors.service.notAvailableHint"))
	return false
}

// handleProfiles serves the collection: list and create. The route's method
// gate admits only GET and POST.
func (s *Server) handleProfiles(w http.ResponseWriter, r *http.Request) {
	if !s.profileStoreAvailable(w, r) {
		return
	}
	if r.Method == http.MethodGet {
		s.handleListProfiles(w, r)
		return
	}
	s.handleCreateProfile(w, r)
}

// handleProfile serves one profile by id. The route's method gate admits only
// GET, PUT and DELETE.
func (s *Server) handleProfile(w http.ResponseWriter, r *http.Request) {
	if !s.profileStoreAvailable(w, r) {
		return
	}
	id := r.PathValue("profileId")
	switch r.Method {
	case http.MethodGet:
		s.handleGetProfile(w, r, id)
	case http.MethodPut:
		s.handleUpdateProfile(w, r, id)
	case http.MethodDelete:
		s.handleDeleteProfile(w, r, id)
	}
}

// handleUpdateProfileSettings saves the sections it is sent to the settings
// block of a profile's config. The settings drawer sends only the section that
// changed, as the operator types and with no If-Match.
func (s *Server) handleUpdateProfileSettings(w http.ResponseWriter, r *http.Request) {
	if !s.profileStoreAvailable(w, r) {
		return
	}
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)
	id := r.PathValue("profileId")

	var settings map[string]json.RawMessage
	if !decodeJSONStrictLocalized(w, r, &settings, MaxBodySizeJSON, logger, localizer) {
		return
	}

	profile, err := s.profiles.UpdateSettings(r.Context(), id, settings, parseIfMatch(r))
	if err != nil {
		s.sendProfileUpdateError(w, r, err)
		return
	}

	w.Header().Set("ETag", profileETag(profile))
	apierr.WriteJSON(w, r, logger, http.StatusOK, s.profileView(r)(profile))
}

// sendProfileLookupError maps a Get failure onto a response.
func (s *Server) sendProfileLookupError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, catalog.ErrNotFound) {
		writeErr(w, r, localErr(r, apierr.NotFound, "errors.profile.notFound", "errors.profile.notFoundHint"))
		return
	}
	writeErr(w, r, internalErr(r, err, "errors.profile.getFailed"))
}

// sendProfileUpdateError maps an Update failure onto a response.
func (s *Server) sendProfileUpdateError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		writeErr(w, r, localErr(r, apierr.NotFound, "errors.profile.notFound", "errors.profile.notFoundHint"))
	case errors.Is(err, catalog.ErrNameExists):
		writeErr(w, r, localErr(r, apierr.Conflict, "errors.profile.nameExists", "errors.profile.nameExistsHint"))
	case errors.Is(err, catalog.ErrConflict):
		writeErr(w, r, localErr(r, apierr.Precondition, "errors.profile.conflict", "errors.profile.conflictHint"))
	case errors.Is(err, catalog.ErrConfigUnreadable):
		writeErr(w, r, localErr(
			r, apierr.InvalidInput, "errors.profile.invalidConfig", "errors.profile.invalidConfigHint",
		).WithField("config").WithCause(err))
	default:
		writeErr(w, r, internalErr(r, err, "errors.profile.updateFailed"))
	}
}

// handleListProfiles returns all profiles.
func (s *Server) handleListProfiles(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	profiles, err := s.profiles.List(r.Context())
	if err != nil {
		writeErr(w, r, internalErr(r, err, "errors.profile.listFailed"))
		return
	}

	response := ProfileListResponse{
		Profiles: make([]ProfileResponse, 0, len(profiles)),
		Total:    len(profiles),
	}
	view := s.profileView(r)
	for _, p := range profiles {
		response.Profiles = append(response.Profiles, view(p))
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, response)
}

// handleCreateProfile creates a new profile.
func (s *Server) handleCreateProfile(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	// multi_client gate: Free/Starter may keep their bootstrap profile,
	// but a SECOND (or later) profile requires Pro. Checked before body
	// decode so we return 422 without scanning the request payload.
	if !s.enforceMultiClientGate(w, r) {
		return
	}

	var req ProfileRequest
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON, logger, localizer) {
		return
	}

	// Preserve the pre-strangle ordering: empty-name 400 fires before the
	// multi_interface gate so the message is stable for an empty over-cap body.
	if req.Name == "" {
		writeErr(
			w,
			r,
			localErr(
				r,
				apierr.InvalidInput,
				"errors.profile.nameRequired",
				"errors.profile.nameRequiredHint",
			).WithField("name"),
		)
		return
	}

	// multi_interface gate (seed#1192): if the saved profile.Config exceeds
	// the Free/Starter 1+1 cap, Pro is required.
	if !s.enforceMultiInterfaceGate(w, r, req.Config) {
		return
	}

	profile, err := s.profiles.Create(r.Context(), catalog.NewProfile{
		Name:        req.Name,
		Description: req.Description,
		ConfigJSON:  string(req.Config),
		IsDefault:   req.IsDefault,
	})
	if err != nil {
		switch {
		case errors.Is(err, catalog.ErrNameRequired):
			writeErr(
				w,
				r,
				localErr(
					r,
					apierr.InvalidInput,
					"errors.profile.nameRequired",
					"errors.profile.nameRequiredHint",
				).WithField("name"),
			)
		case errors.Is(err, catalog.ErrNameExists):
			writeErr(w, r, localErr(r, apierr.Conflict, "errors.profile.nameExists", "errors.profile.nameExistsHint"))
		case errors.Is(err, catalog.ErrConfigUnreadable):
			s.sendProfileUpdateError(w, r, err)
		default:
			writeErr(w, r, internalErr(r, err, "errors.profile.createFailed"))
		}
		return
	}

	apierr.WriteJSON(w, r, logger, http.StatusCreated, s.profileView(r)(profile))
}

// handleGetProfile returns a single profile by ID.
func (s *Server) handleGetProfile(w http.ResponseWriter, r *http.Request, id string) {
	logger := logging.FromContext(r.Context())

	profile, err := s.profiles.Get(r.Context(), id)
	if err != nil {
		s.sendProfileLookupError(w, r, err)
		return
	}

	w.Header().Set("ETag", profileETag(profile))
	apierr.WriteJSON(w, r, logger, http.StatusOK, s.profileView(r)(profile))
}

// handleUpdateProfile updates an existing profile.
func (s *Server) handleUpdateProfile(w http.ResponseWriter, r *http.Request, id string) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	var req ProfileRequest
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON, logger, localizer) {
		return
	}

	// multi_interface gate (seed#1192): done before the DB read so a 422
	// short-circuits without a wasted query.
	if req.Config != nil && !s.enforceMultiInterfaceGate(w, r, req.Config) {
		return
	}

	update := catalog.ProfileUpdate{
		Name:        req.Name,
		Description: req.Description,
		IsDefault:   req.IsDefault,
	}
	if req.Config != nil {
		if err := json.Unmarshal(req.Config, &update.Config); err != nil {
			s.sendProfileUpdateError(w, r, fmt.Errorf("%w: %w", catalog.ErrConfigUnreadable, err))
			return
		}
	}

	// Optimistic concurrency (ADR re-arch Phase 5): an If-Match ETag, when
	// present, makes the write conditional on the profile not having changed
	// since the caller read it. Absent (or "*") => unconditional, as before.
	profile, err := s.profiles.Update(r.Context(), id, update, parseIfMatch(r))
	if err != nil {
		s.sendProfileUpdateError(w, r, err)
		return
	}

	w.Header().Set("ETag", profileETag(profile))
	apierr.WriteJSON(w, r, logger, http.StatusOK, s.profileView(r)(profile))
}

// profileETag returns the strong ETag for a profile — its row_version, the
// monotonic optimistic-concurrency token, wrapped in quotes per RFC 9110. Unlike
// the prior updated_at token it is exact, so a sub-second double-write conflicts.
func profileETag(p catalog.Profile) string {
	return `"` + strconv.FormatInt(p.RowVersion, 10) + `"`
}

// parseIfMatch returns the bare ETag value from the request's If-Match header,
// or "" when absent or "*" (i.e. unconditional). Surrounding quotes and an
// optional weak-validator prefix are stripped.
func parseIfMatch(r *http.Request) string {
	v := strings.TrimSpace(r.Header.Get("If-Match"))
	if v == "" || v == "*" {
		return ""
	}
	v = strings.TrimPrefix(v, "W/")
	return strings.Trim(v, `"`)
}

// handleDeleteProfile deletes a profile.
func (s *Server) handleDeleteProfile(w http.ResponseWriter, r *http.Request, id string) {
	logger := logging.FromContext(r.Context())

	err := s.profiles.Delete(r.Context(), id)
	switch {
	case err == nil:
		apierr.WriteJSON(w, r, logger, http.StatusOK, StatusMessageResponse{
			Status:  "success",
			Message: "Profile deleted successfully",
		})
	case errors.Is(err, catalog.ErrNotFound):
		writeErr(w, r, localErr(r, apierr.NotFound, "errors.profile.notFound", "errors.profile.notFoundHint"))
	case errors.Is(err, catalog.ErrDeleteDefault):
		writeErr(
			w,
			r,
			localErr(
				r,
				apierr.Precondition,
				"errors.profile.cannotDeleteDefault",
				"errors.profile.cannotDeleteDefaultHint",
			),
		)
	case errors.Is(err, catalog.ErrDeleteActive):
		writeErr(
			w,
			r,
			localErr(
				r,
				apierr.Precondition,
				"errors.profile.cannotDeleteActive",
				"errors.profile.cannotDeleteActiveHint",
			),
		)
	default:
		writeErr(w, r, internalErr(r, err, "errors.profile.deleteFailed"))
	}
}

// handleActiveProfile returns the currently active profile.
func (s *Server) handleActiveProfile(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	if !s.profiles.Available() {
		writeErr(
			w,
			r,
			localErr(r, apierr.Unavailable, "errors.profile.dbNotAvailable", "errors.service.notAvailableHint"),
		)
		return
	}

	profile, err := s.profiles.ActiveProfile(r.Context())
	if err != nil {
		switch {
		case errors.Is(err, catalog.ErrNoActiveOrDefault):
			writeErr(
				w,
				r,
				localErr(
					r,
					apierr.NotFound,
					"errors.profile.noActiveOrDefault",
					"errors.profile.noActiveOrDefaultHint",
				),
			)
		case errors.Is(err, catalog.ErrActiveNotFound):
			writeErr(
				w,
				r,
				localErr(r, apierr.NotFound, "errors.profile.activeNotFound", "errors.profile.activeNotFoundHint"),
			)
		case errors.Is(err, catalog.ErrDefaultLookup):
			writeErr(w, r, internalErr(r, err, "errors.profile.getDefaultFailed"))
		case errors.Is(err, catalog.ErrActiveLookup):
			writeErr(w, r, internalErr(r, err, "errors.profile.getActiveFailed"))
		default:
			writeErr(w, r, internalErr(r, err, "errors.profile.getFailed"))
		}
		return
	}

	w.Header().Set("ETag", profileETag(profile))
	apierr.WriteJSON(w, r, logger, http.StatusOK, s.profileView(r)(profile))
}

// handleSetActiveProfile sets the active profile and applies its settings.
func (s *Server) handleSetActiveProfile(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	if !s.profiles.Available() {
		writeErr(
			w,
			r,
			localErr(r, apierr.Unavailable, "errors.profile.dbNotAvailable", "errors.service.notAvailableHint"),
		)
		return
	}

	var req ProfileSwitchRequest
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON, logger, localizer) {
		return
	}

	// SetActiveProfile sets the active profile and (via the use-case's LiveConfig
	// applier) applies its saved settings to the running config, persisting them.
	// A malformed saved config is skipped best-effort inside the use-case; only a
	// failed persist surfaces here as ErrConfigApply (#781, #782).
	profile, err := s.profiles.SetActiveProfile(r.Context(), req.ProfileID)
	if err != nil {
		switch {
		case errors.Is(err, catalog.ErrIDRequired):
			writeErr(
				w,
				r,
				localErr(
					r,
					apierr.InvalidInput,
					"errors.profile.idRequired",
					"errors.profile.idRequiredHint",
				).WithField("profileId"),
			)
		case errors.Is(err, catalog.ErrNotFound):
			writeErr(w, r, localErr(r, apierr.NotFound, "errors.profile.notFound", "errors.profile.notFoundHint"))
		case errors.Is(err, catalog.ErrConfigApply):
			writeErr(w, r, osErr(r, err, "errors.config.failedToSave"))
		default:
			writeErr(w, r, internalErr(r, err, "errors.profile.setActiveFailed"))
		}
		return
	}

	// Broadcast profile change via SSE
	s.sseHub().Broadcast(Message{
		Type: "profileChanged",
		Payload: map[string]any{
			"profile_id":   profile.ID,
			"profile_name": profile.Name,
		},
	})

	apierr.WriteJSON(w, r, logger, http.StatusOK, ProfileSwitchResponse{
		Message: "Active profile updated",
		Profile: s.profileView(r)(profile),
	})
}

// profileView returns how this request's user is shown a profile: no receiver
// secret, sealed or not, and for one who may not edit alerting only the host of
// the webhook.
func (s *Server) profileView(r *http.Request) func(catalog.Profile) ProfileResponse {
	show := config.ProfileForReader
	if s.callerEditsAlerting(r) {
		show = config.ProfileForOperator
	}
	logger := logging.FromContext(r.Context())
	return func(p catalog.Profile) ProfileResponse {
		shown, err := show(p.ConfigJSON)
		if err != nil {
			logger.WarnContext(r.Context(), "profile settings are unreadable, showing none",
				"profile_id", p.ID, "error", err)
		}
		p.ConfigJSON = shown
		return profileToResponse(p)
	}
}

// callerEditsAlerting reports whether the caller may change the alert
// receivers, which PUT /settings allows from operator up.
func (s *Server) callerEditsAlerting(r *http.Request) bool {
	role, ok := s.callerRole(r)
	return ok && roles.Rank(role) >= roles.Rank(roles.Operator)
}

// profileToResponse converts a use-case profile to an API response.
func profileToResponse(p catalog.Profile) ProfileResponse {
	configJSON := json.RawMessage("{}")
	if p.ConfigJSON != "" {
		configJSON = json.RawMessage(p.ConfigJSON)
	}

	return ProfileResponse{
		ID:          p.ID,
		Name:        p.Name,
		Description: p.Description,
		Config:      configJSON,
		IsDefault:   p.IsDefault,
		CreatedAt:   p.CreatedAt.Format(time.RFC3339),
		UpdatedAt:   p.UpdatedAt.Format(time.RFC3339),
	}
}
