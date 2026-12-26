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
// NetworkManager renews a lease only by starting the connection again, so a
// caller on that connection can lose the answer; the renewal runs to its end.
func (s *Server) handleRenewDHCPLease(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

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
		writeErr(w, r, renewErr(r, err))

		return
	}

	logger.InfoContext(r.Context(), "DHCP lease renewed", "interface", req.Interface)
	apierr.WriteJSON(w, r, logger, http.StatusOK, RenewDHCPLeaseResponse{
		Status:    statusSuccess,
		Interface: req.Interface,
	})
}

func renewErr(r *http.Request, err error) *apierr.Error {
	if refused := helperRefusal(r, err); refused != nil {
		return refused
	}
	switch {
	case errors.Is(err, dhcp.ErrRenewUnsupported):
		return localErr(r, apierr.Precondition,
			"errors.network.notPossible", "errors.network.notPossibleHint").WithCause(err)
	case errors.Is(err, dhcp.ErrNoLease):
		return localErr(r, apierr.Precondition, "errors.dhcp.noLease", "errors.dhcp.noLeaseHint").WithCause(err)
	}
	return osErr(r, err, "errors.dhcp.renewFailed")
}

// renewLease forces the renewal, through the server's seam when a test has set
// one: the real one would renew the lease of the machine running the tests.
func (s *Server) renewLease(ctx context.Context, interfaceName string) error {
	if s.renewLeaseFn != nil {
		return s.renewLeaseFn(ctx, interfaceName)
	}

	return dhcp.RenewLease(ctx, interfaceName)
}
