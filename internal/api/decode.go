package api

import (
	"log/slog"
	"net/http"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/i18n"
)

// decodeJSONStrict decodes r.Body into dst through [apierr.DecodeJSON] (body
// cap, unknown fields refused, nothing after the object). On failure it writes
// the error and returns false; the caller returns immediately.
//
// Use this for handler call sites that do not already hold a [HandlerContext];
// for HandlerContext-based handlers, prefer [HandlerContext.DecodeJSONOrFail].
//
// Pick maxSize from the constants in limits.go ([MaxBodySizeAuth],
// [MaxBodySizeConfig], [MaxBodySizeJSON], …) — never pass an unnamed literal.
func decodeJSONStrict(w http.ResponseWriter, r *http.Request, dst any, maxSize int64) bool {
	if err := apierr.DecodeJSON(w, r, dst, maxSize); err != nil {
		writeErr(w, r, err)
		return false
	}
	return true
}

// DecodeJSONOrFail is the HandlerContext-flavoured wrapper around
// decodeJSONStrict. Same contract: returns false (and has already written
// the error) if the body was unreadable or malformed; the caller should
// return immediately.
func (c *HandlerContext) DecodeJSONOrFail(dst any, maxSize int64) bool {
	return decodeJSONStrict(c.W, c.R, dst, maxSize)
}

// invalidRequestBodyKey is the i18n message key for the localized "Invalid
// request body" message.
const invalidRequestBodyKey = "errors.api.invalidRequestBody"

// decodeJSONStrictLocalized is decodeJSONStrict with seed's localized message
// in place of foundation's English one, and a WARN "Invalid request body" log
// line carrying the decode cause.
func decodeJSONStrictLocalized(
	w http.ResponseWriter,
	r *http.Request,
	dst any,
	maxSize int64,
	logger *slog.Logger,
	localizer *i18n.Localizer,
) bool {
	return decodeJSONStrictLocalizedWith(w, r, dst, maxSize, logger, localizer)
}

// decodeJSONStrictLocalizedWith is decodeJSONStrictLocalized with extra
// structured fields (client_ip on auth flows, username on MFA verifications)
// on the WARN line: auth, MFA and recovery endpoints keep that audit
// breadcrumb for spotting brute-force patterns.
func decodeJSONStrictLocalizedWith(
	w http.ResponseWriter,
	r *http.Request,
	dst any,
	maxSize int64,
	logger *slog.Logger,
	localizer *i18n.Localizer,
	extraAttrs ...any,
) bool {
	err := apierr.DecodeJSON(w, r, dst, maxSize)
	if err == nil {
		return true
	}
	attrs := append([]any{"error", err}, extraAttrs...)
	logger.WarnContext(r.Context(), "Invalid request body", attrs...)
	writeErr(w, r, apierr.New(
		apierr.InvalidInput,
		localizer.T(invalidRequestBodyKey),
		localizer.T("errors.api.invalidRequestBodyHint"),
	))
	return false
}
