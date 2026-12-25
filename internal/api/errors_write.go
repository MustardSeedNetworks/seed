package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/apierr/classify"

	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/validation"
)

// internalHintKey is the next step for a fault the operator cannot correct
// from the request: the cause is in the service log under the request ID the
// response carries.
const internalHintKey = "errors.api.internalHint"

// writeErr writes err in the fleet's one error shape (roots apierr,
// ADR-0006): {code, message, hint, field, requestId, retryAfter}, with the
// status the code maps to. apierr logs the failure and its cause under the
// request ID, so a handler never logs a failure it also writes. An err that
// is not an *apierr.Error is an internal fault: the client is told only that,
// with the request ID, never the raw text.
func writeErr(w http.ResponseWriter, r *http.Request, err error) {
	logger := logging.GetLogger()
	if userID := logging.UserIDFromContext(r.Context()); userID != "" {
		logger = logger.With("user_id", userID)
	}
	apierr.Write(w, r, logger, err)
}

// localErr is an operator error whose message (what happened and why) and
// hint (the next step) are i18n keys, rendered in the request's language.
// hintKey is "" only when there is genuinely nothing the operator can do.
func localErr(r *http.Request, code apierr.Code, messageKey, hintKey string) *apierr.Error {
	loc := i18n.FromRequest(r)
	hint := ""
	if hintKey != "" {
		hint = loc.T(hintKey)
	}
	return apierr.New(code, loc.T(messageKey), hint)
}

// internalErr is a fault the operator cannot correct from the request (a
// store or encoder failure). messageKey names what failed; the cause is
// logged under the request ID and never sent.
func internalErr(r *http.Request, cause error, messageKey string) *apierr.Error {
	return localErr(r, apierr.Internal, messageKey, internalHintKey).WithCause(cause)
}

// osErr is the failure of an operating-system operation: a socket, an
// interface, a route, a file. classify names the condition it recognises
// (no raw-socket privilege, address in use, interface missing, unreachable,
// path permission) with this platform's next step; anything else is an
// internal fault naming what failed.
func osErr(r *http.Request, cause error, messageKey string) *apierr.Error {
	if e := classify.Cause(cause); e != nil {
		return e
	}
	return internalErr(r, cause, messageKey)
}

// errDBNotOpen is the 503 for a handler whose store has no database behind it.
func errDBNotOpen(message string) *apierr.Error {
	return apierr.New(apierr.Unavailable, message,
		"The service log from startup names why the database did not open; fix that, then restart the service.")
}

// internalErrMsg is internalErr for a handler whose messages are literal
// English: message names what failed, cause is logged and never sent.
func internalErrMsg(r *http.Request, cause error, message string) *apierr.Error {
	return apierr.Wrap(cause, apierr.Internal, message, i18n.FromRequest(r).T(internalHintKey))
}

// osErrMsg is osErr for literal-English handlers: an operating-system
// condition classify recognises names its next step; anything else is an
// internal fault.
func osErrMsg(r *http.Request, cause error, message string) *apierr.Error {
	if e := classify.Cause(cause); e != nil {
		return e
	}
	return internalErrMsg(r, cause, message)
}

// writeMethodNotAllowed answers a method a multi-method handler does not
// serve exactly as the Registrar's method gate does (405, same shape), for the
// handlers that dispatch on r.Method themselves.
func writeMethodNotAllowed(w http.ResponseWriter, r *http.Request) {
	apierr.ErrorFunc(logging.GetLogger())(w, r, http.StatusMethodNotAllowed, "method_not_allowed",
		i18n.FromRequest(r).T("errors.api.methodNotAllowed"))
}

// interfaceNameErr answers a name that validation.ValidateInterface refused in
// field: an interface that is not there, which may be unplugged, a name that is
// none, or interfaces that Seed could not read.
func interfaceNameErr(r *http.Request, cause error, field string) *apierr.Error {
	if errors.Is(cause, validation.ErrInterfaceNotFound) {
		return localErr(r, apierr.InterfaceNotFound, "errors.network.interfaceNotFound",
			"errors.network.interfaceNotFoundHint").WithField(field)
	}
	if errors.Is(cause, validation.ErrInterfacesUnreadable) {
		return internalErr(r, cause, "errors.network.refreshFailed")
	}
	return localErr(r, apierr.InvalidInput, "errors.network.invalidInterface",
		"errors.network.invalidInterfaceHint").WithField(field)
}

// withReason is a refusal's message: what was refused (messageKey) and why,
// in the operator-written reason the validator returned ("at least one
// recipient is required"). The reason belongs in the message, the "why";
// the hint stays the next step.
func withReason(loc *i18n.Localizer, messageKey, reason string) string {
	return strings.TrimSuffix(loc.T(messageKey), ".") + ": " + strings.TrimSuffix(reason, ".") + "."
}
