package api

// server_middleware.go contains the http.Handler middlewares applied in front
// of the route registry: foundation's security headers and CORS guard, and the
// non-API body size limit. Panic recovery belongs to the Registrar.

import (
	"net/http"
	"strings"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"
	"github.com/MustardSeedNetworks/foundation/pkg/httpserver/route"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// contentSecurityPolicy admits only the daemon's own origin, plus the live
// update socket. The UI has no inline script or style (#532).
const contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; " +
	"img-src 'self' data:; connect-src 'self' ws: wss:; object-src 'none'; base-uri 'self'; " +
	"form-action 'self'; frame-ancestors 'none'"

// newTransport returns seed's browser policy for every response: foundation's
// hardening headers, the body cap on non-API paths, and the cross-origin gate.
// Only the origins the operator listed in security.allowed_origins are
// admitted; private-network and loopback pages are not admitted by default,
// because a hostile page elsewhere on the LAN could otherwise act with the
// operator's session. An origin that is not of the exact form a browser sends
// refuses startup.
func newTransport(allowedOrigins []string) (route.Middleware, error) {
	headers, err := route.SecurityHeaders(contentSecurityPolicy)
	if err != nil {
		return nil, err
	}
	cors, err := route.CORS{
		Origins: allowedOrigins,
		Headers: []string{stepUpHeader},
	}.Middleware(apierr.ErrorFunc(logging.GetLogger()))
	if err != nil {
		return nil, err
	}
	return func(next http.Handler) http.Handler {
		return headers(bodyLimitMiddleware(cors(next)))
	}, nil
}

// bodyLimitMiddleware caps request bodies on NON-API paths (a DoS backstop for
// the SPA/static + infra routes). Per-route body limits for /api/v1 are
// authoritative in the capability registry (route.Route.MaxBodyBytes, applied
// by the Registrar), so a path-switch here would be a second, drift-prone source of
// truth — the registry is the single source (ADR-0002).
func bodyLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, APIVersionPrefix) {
			r.Body = http.MaxBytesReader(w, r.Body, MaxBodySizeDefault)
		}
		next.ServeHTTP(w, r)
	})
}
