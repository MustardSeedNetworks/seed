package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/dhcp"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/validation"
)

// RenewDHCPLeaseRequest asks for a forced DHCP renewal on one interface.
//
// The interface is required rather than defaulted. A renewal changes the
// host's own addressing, and inferring which interface to do that to is not a
// guess worth making on the operator's behalf.
type RenewDHCPLeaseRequest struct {
	Interface string `json:"interface" validate:"required"`
}

// RenewDHCPLeaseResponse acknowledges a renewed lease and names the interface.
type RenewDHCPLeaseResponse struct {
	Status    string `json:"status"    jsonschema:"enum=success"`
	Interface string `json:"interface"`
}

// handleRenewDHCPLease handles POST /api/v1/telemetry/dhcp/renew.
//
// Registered operator+ and behind CSRF: this restarts the DHCP client on a
// live interface, which can return a different address and, on a misconfigured
// network, none at all. That is the hazard seed#50 describes, so it is gated
// like the other persistent-write routes rather than registered plainly.
//
// Platforms that cannot do it are refused up front with 501 rather than
// attempted and failed, matching how the VLAN handler declines.
func (s *Server) handleRenewDHCPLease(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	if !s.renewSupported() {
		writeErr(
			w,
			r,
			localErr(r, apierr.Precondition, "errors.dhcp.renewNotSupported", "errors.dhcp.renewNotSupportedHint"),
		)

		return
	}

	var req RenewDHCPLeaseRequest
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON, logger, localizer) {
		return
	}
	if req.Interface == "" {
		writeErr(
			w,
			r,
			apierr.Invalid(
				"interface",
				localizer.T("errors.dhcp.interfaceRequired"),
				localizer.T("errors.network.invalidInterfaceHint"),
			),
		)

		return
	}
	// The name is logged on both the success and failure paths below, and it
	// arrives straight from the request body. ValidateInterface admits no control
	// character, so a caller cannot smuggle a newline through and forge a second
	// log entry (CWE-117).
	// The rejection itself deliberately logs err and not the value, which would
	// reintroduce exactly what this guards against.
	if err := validation.ValidateInterface(req.Interface); err != nil {
		logger.WarnContext(r.Context(), "Invalid interface", "error", err)
		writeErr(w, r, interfaceNameErr(r, err, "interface"))

		return
	}

	if !s.requireApprovedInterface(w, r, req.Interface, actionDHCPRenew) {
		return
	}

	if err := s.renewLease(r.Context(), req.Interface); err != nil {
		// An unsupported platform can also surface here when the managing
		// client disappears between the check above and the attempt.
		if errors.Is(err, dhcp.ErrRenewUnsupported) {
			writeErr(w, r, localErr(r, apierr.Precondition,
				"errors.dhcp.renewNotSupported", "errors.dhcp.renewNotSupportedHint").WithCause(err))
			return
		}
		if errors.Is(err, dhcp.ErrRenewAmbiguous) {
			writeErr(w, r, localErr(r, apierr.Precondition, "errors.dhcp.renewAmbiguous",
				"errors.dhcp.renewAmbiguousHint").WithField("interface").WithCause(err))
			return
		}
		writeErr(w, r, osErr(r, err, "errors.dhcp.renewFailed"))

		return
	}

	logger.InfoContext(r.Context(), "DHCP lease renewed", "interface", req.Interface)
	apierr.WriteJSON(w, r, logger, http.StatusOK, RenewDHCPLeaseResponse{
		Status:    statusSuccess,
		Interface: req.Interface,
	})
}

// renewSupported reports platform support, through the server's seam when a
// test has set one.
//
// The seam exists because the real function's counterpart, renewLease, would
// renew the DHCP lease of the machine running the tests -- not something a
// unit test may do to its host. Nil means production.
func (s *Server) renewSupported() bool {
	if s.renewSupportedFn != nil {
		return s.renewSupportedFn()
	}

	return dhcp.RenewSupported()
}

// renewLease forces the renewal, through the server's seam when a test has set
// one. Nil means production.
func (s *Server) renewLease(ctx context.Context, interfaceName string) error {
	if s.renewLeaseFn != nil {
		return s.renewLeaseFn(ctx, interfaceName)
	}

	return dhcp.RenewLease(ctx, interfaceName)
}
