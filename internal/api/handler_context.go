package api

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// ============================================================================
// Shared Handler Context (fixes #544 - consolidate duplicate error methods)
// ============================================================================

// HandlerContext provides common utilities for HTTP handlers.
// It bundles response writer, request, logger, and localizer for cleaner handler code.
type HandlerContext struct {
	W         http.ResponseWriter
	R         *http.Request
	Logger    *slog.Logger
	Localizer *i18n.Localizer
}

// NewHandlerContext creates a new handler context from an HTTP request.
// It automatically extracts the logger and localizer from the request context.
func NewHandlerContext(w http.ResponseWriter, r *http.Request) *HandlerContext {
	return &HandlerContext{
		W:         w,
		R:         r,
		Logger:    logging.FromContext(r.Context()),
		Localizer: i18n.FromRequest(r),
	}
}

// ============================================================================
// JSON Helpers
// ============================================================================

// DecodeJSON reads and decodes JSON from the request body.
// It applies a MaxBytesReader to prevent memory exhaustion attacks.
// Returns an error if the body exceeds maxSize or JSON is invalid.
func (c *HandlerContext) DecodeJSON(v any, maxSize int64) error {
	c.R.Body = http.MaxBytesReader(c.W, c.R.Body, maxSize)

	decoder := json.NewDecoder(c.R.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(v); err != nil {
		return err
	}

	// Ensure no additional data after the JSON object
	if decoder.More() {
		return io.ErrUnexpectedEOF
	}

	return nil
}

// SendJSON sends a JSON response with the given status code.
// Logs an error if encoding fails.
func (c *HandlerContext) SendJSON(status int, v any) {
	apierr.WriteJSON(c.W, c.R, c.Logger, status, v)
}

// SendOK sends a 200 OK JSON response.
func (c *HandlerContext) SendOK(v any) {
	apierr.WriteJSON(c.W, c.R, c.Logger, http.StatusOK, v)
}

// SendCreated sends a 201 Created JSON response.
func (c *HandlerContext) SendCreated(v any) {
	apierr.WriteJSON(c.W, c.R, c.Logger, http.StatusCreated, v)
}

// SendNoContent sends a 204 No Content response.
func (c *HandlerContext) SendNoContent() {
	c.W.WriteHeader(http.StatusNoContent)
}
