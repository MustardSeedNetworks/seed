package logging

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MustardSeedNetworks/foundation/pkg/httpserver/route"
)

// ExportSetGlobalLogger sets the global logger for testing.
func ExportSetGlobalLogger(l *slog.Logger) {
	setLogger(l)
}

// ExportClearGlobalLogger clears the global logger for testing.
func ExportClearGlobalLogger() {
	clearLogger()
}

// ExportUserIDKeyValue returns the userIDKey for testing.
func ExportUserIDKeyValue() any {
	return userIDKey
}

// ContextWithRequestID returns parent carrying an ID the route Registrar
// assigned, and that ID. The Registrar is the only producer of request IDs, so
// a test obtains one the way production does: by serving a request through it.
func ContextWithRequestID(parent context.Context, tb testing.TB) (context.Context, string) {
	tb.Helper()
	reg := route.New(route.Config{
		Error:        func(http.ResponseWriter, *http.Request, int, string, string) {},
		MaxBodyBytes: 1,
		Logger:       slog.New(slog.DiscardHandler),
	})
	var served *http.Request
	reg.Register(route.Route{Path: "/", Handler: func(_ http.ResponseWriter, r *http.Request) { served = r }})
	reg.Handler().ServeHTTP(httptest.NewRecorder(),
		httptest.NewRequestWithContext(parent, http.MethodGet, "/", http.NoBody))
	id := route.RequestID(served.Context())
	if id == "" {
		tb.Fatal("the Registrar assigned no request ID")
	}
	return served.Context(), id
}
