package api

// Wired device authorization (S6-3d): the class an operator gives a discovered
// device, keyed by hardware address. Reading and setting a class works at
// every tier, like the inventory it annotates; the alerts for unauthorized and
// flagged devices are Pro, as alerting is.

import (
	"errors"
	"net/http"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
	discoveryanomaly "github.com/MustardSeedNetworks/seed/internal/discovery/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

const deviceAuthorizationsPath = APIVersionPrefix + "/security/devices/authorizations"

// DeviceAuthorizationResponse is one device's class and who set it when.
type DeviceAuthorizationResponse struct {
	MAC   string    `json:"mac"`
	Class string    `json:"class"`
	SetBy string    `json:"setBy"`
	SetAt time.Time `json:"setAt"`
}

// DeviceAuthorizationsResponse is every classed device. A device that is not
// in it is unknown.
type DeviceAuthorizationsResponse struct {
	Authorizations []DeviceAuthorizationResponse `json:"authorizations"`
}

// DeviceAuthorizationRequest sets a device's class: authorized, neighbor,
// flagged, unauthorized, or unknown to remove it.
type DeviceAuthorizationRequest struct {
	Class string `json:"class"`
}

func deviceAuthorizationResponse(a discovery.DeviceAuthorization) DeviceAuthorizationResponse {
	return DeviceAuthorizationResponse{MAC: a.MAC, Class: string(a.Class), SetBy: a.SetBy, SetAt: a.SetAt}
}

// deviceAuthorizations is the service, or nil after answering 503 when no
// database is open.
func (s *Server) deviceAuthorizations(w http.ResponseWriter, r *http.Request) *discoveryanomaly.Authorizations {
	if s.deviceAuth == nil {
		writeErr(w, r, localErr(r, apierr.Unavailable,
			"errors.deviceAuthorization.storeUnavailable", "errors.service.notAvailableHint"))
	}
	return s.deviceAuth
}

// handleDeviceAuthorizations serves GET /api/v1/security/devices/authorizations.
func (s *Server) handleDeviceAuthorizations(w http.ResponseWriter, r *http.Request) {
	auths := s.deviceAuthorizations(w, r)
	if auths == nil {
		return
	}
	list, err := auths.List(r.Context())
	if err != nil {
		writeErr(w, r, internalErr(r, err, "errors.deviceAuthorization.readFailed"))
		return
	}
	out := make([]DeviceAuthorizationResponse, len(list))
	for i, a := range list {
		out[i] = deviceAuthorizationResponse(a)
	}
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK,
		DeviceAuthorizationsResponse{Authorizations: out})
}

// handleDeviceAuthorization serves PUT
// /api/v1/security/devices/{mac}/authorization.
func (s *Server) handleDeviceAuthorization(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	auths := s.deviceAuthorizations(w, r)
	if auths == nil {
		return
	}
	var req DeviceAuthorizationRequest
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON, logger, i18n.FromRequest(r)) {
		return
	}
	rec, before, err := auths.Set(r.Context(), r.PathValue("mac"),
		discovery.AuthorizationClass(req.Class), s.usernameFromRequest(r), time.Now())
	switch {
	case err == nil:
		s.recordAudit(r, "device.authorization.updated", auditResourceDevice, rec.MAC,
			DeviceAuthorizationRequest{Class: string(before)}, DeviceAuthorizationRequest{Class: string(rec.Class)})
		apierr.WriteJSON(w, r, logger, http.StatusOK, deviceAuthorizationResponse(rec))
	case errors.Is(err, discoveryanomaly.ErrInvalidClass):
		writeErr(w, r, localErr(r, apierr.InvalidInput,
			"errors.deviceAuthorization.invalidClass",
			"errors.deviceAuthorization.invalidClassHint").WithField("class"))
	case errors.Is(err, discoveryanomaly.ErrInvalidMAC):
		writeErr(w, r, localErr(r, apierr.InvalidInput,
			"errors.deviceAuthorization.invalidMac",
			"errors.deviceAuthorization.invalidMacHint").WithField("mac"))
	default:
		writeErr(w, r, internalErr(r, err, "errors.deviceAuthorization.writeFailed"))
	}
}
