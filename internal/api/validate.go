package api

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/go-playground/validator/v10"

	"github.com/MustardSeedNetworks/seed/internal/i18n"
)

// dtoValidator is the package-level validator instance used to enforce
// struct-tag rules on HTTP request DTOs. Registered with a json-tag-name
// function so error namespaces match what clients sent on the wire.
//
//nolint:gochecknoglobals // process-wide validator; matches existing pattern in handlers_mfa.go
var dtoValidator = newDTOValidator()

func newDTOValidator() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())
	v.RegisterTagNameFunc(jsonFieldName)
	return v
}

func jsonFieldName(field reflect.StructField) string {
	tag := field.Tag.Get("json")
	if tag == "" || tag == "-" {
		return ""
	}
	name, _, _ := strings.Cut(tag, ",")
	return name
}

// validateStruct runs the struct-tag validator against dto and, on failure,
// writes a localized 400 response and returns false. The caller should
// return immediately when this returns false.
//
// Pair this with decodeJSONStrictLocalized: decode first, then validate
// the populated struct. The two helpers together close the loop on
// boundary input — strict shape via the decoder, semantic constraints
// via the validator.
//
// The error is invalid_input; its hint lists the failing field paths and
// its field names the first, so a client can point at the input.
func validateStruct(
	w http.ResponseWriter,
	r *http.Request,
	dto any,
	localizer *i18n.Localizer,
) bool {
	if err := dtoValidator.Struct(dto); err != nil {
		e := apierr.New(apierr.InvalidInput, localizer.T("errors.validation.failed"), "").WithCause(err)
		if verrs, ok := errors.AsType[validator.ValidationErrors](err); ok && len(verrs) > 0 {
			// The failing field paths are the next step: they name what to fix.
			e.Hint = localizer.TWithData("errors.validation.failedHint",
				map[string]any{"fields": formatValidationErrors(verrs)})
			e = e.WithField(fieldPath(verrs[0]))
		}
		writeErr(w, r, e)
		return false
	}
	return true
}

// formatValidationErrors collapses a ValidationErrors slice into a
// human-readable string suitable for the `details` field of the error
// envelope. Each line is one failing field rendered as
// `<json-path>: <rule>` (e.g., `username: required`).
// fieldPath is fe's path as the client sent it: validator/v10's leading
// struct-name prefix stripped ("LoginRequest.username" becomes "username").
func fieldPath(fe validator.FieldError) string {
	ns := fe.Namespace()
	if idx := strings.IndexByte(ns, '.'); idx >= 0 {
		return ns[idx+1:]
	}
	return ns
}

func formatValidationErrors(verrs validator.ValidationErrors) string {
	parts := make([]string, 0, len(verrs))
	for _, fe := range verrs {
		// Strip the leading struct-name prefix added by validator/v10 so
		// the path the client sees matches the JSON they sent. Example:
		// "LoginRequest.username" → "username".
		parts = append(parts, fmt.Sprintf("%s: %s", fieldPath(fe), fe.Tag()))
	}
	return strings.Join(parts, "; ")
}
