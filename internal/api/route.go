package api

// route.go wires seed's policy into the fleet's capability registry
// (roots pkg/httpserver/route, ADR-0002). Routes are declared as data and
// the shared Registrar composes each one's policy in its one canonical order —
// limiter → auth → method gate → CSRF → feature → scope → body cap — wrapped in
// request ID, access log and panic recovery. This file supplies only what that
// order does not decide: its authentication chain, its
// CSRF session key, its role gate, its licence gate and its endpoint limiter.
// scripts/check-route-policy.sh keeps every route on the Registrar.

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/csrf"
	"github.com/MustardSeedNetworks/roots/pkg/httpserver/route"
	"github.com/MustardSeedNetworks/roots/pkg/stepup"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// Route.Limiter names: the shared endpoint limiter, the one on starting a
// single sign-on, and the one on the SSO step-up's method and claim.
const (
	limitEndpoint  = "endpoint"
	limitSSO       = "sso"
	limitStepUpSSO = "stepUpSSO"
)

// middlewareError answers a refusal the route middleware made. One for the CSRF
// token names the header, so the page can tell it from "you may not do this":
// when another tab renews the session they share, this one still holds the old
// session's token, and fetching the new one is all it takes.
func middlewareError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	switch code {
	case csrf.CodeMissing, csrf.CodeExpired, csrf.CodeInvalid:
		writeErr(w, r, apierr.Wrap(errors.New("middleware code "+code), apierr.PermissionDenied, message,
			"Reload the page so it fetches a fresh security token, then retry. "+
				"A script must fetch a new token for its session and send it in the `"+csrf.HeaderName+"` header.").
			WithField(csrf.HeaderName))
	default:
		apierr.ErrorFunc(logging.GetLogger())(w, r, status, code, message)
	}
}

// newRegistrar builds the Registrar over this server's policy. It reads the
// auth manager, CSRF manager and endpoint limiter when called, so build it
// after they are set.
func (s *Server) newRegistrar() *route.Registrar {
	return route.New(route.Config{
		Error:        middlewareError,
		MaxBodyBytes: MaxBodySizeJSON,
		Logger:       logging.GetLogger(),
		Auth:         s.authenticate(s.identityTokens.Resolve),
		AuthAgain:    s.authenticate(s.identityTokens.Find), // one request is one use of a token
		CSRF:         s.csrfManager(),
		SessionKey:   s.csrfSessionKey,
		Scope:        s.scopeGate,
		Feature:      s.featureGate,
		Limiters: map[string]route.Middleware{
			limitEndpoint:  s.endpointRateLimit,
			limitSSO:       s.ssoRateLimit,
			limitStepUpSSO: s.stepUpSSORateLimit,
		},
	})
}

// RouteManifest returns every route the registry declares, in registration
// order, without starting a daemon: registration only composes closures, so a
// Server carrying just the auth manager, CSRF manager and endpoint limiter
// registers the full set. It is what cmd/seed-openapi documents.
func RouteManifest() []route.Policy {
	s := &Server{
		authMgr:          auth.NewManager("", ""),
		csrf:             csrf.NewManager(),
		endpointLimiter:  newEndpointLimiter(),
		ssoLimiter:       newSSOLimiter(),
		stepUpSSOLimiter: newStepUpSSOLimiter(),
		stepUps:          stepup.New(nil, nil),
	}
	defer s.csrf.Stop()
	s.setupRoutes()
	return s.routes.Policies()
}

// authenticate admits a request carrying a personal access token or a live
// session. The PAT middleware runs first so an `sd_pat_…` bearer is resolved
// before the session middleware would reject it as a malformed token.
func (s *Server) authenticate(resolveToken tokenResolver) route.Middleware {
	return func(next http.Handler) http.Handler {
		return apiTokenMiddleware(resolveToken, s.resolveClientID, s.proxies,
			auth.SessionMiddleware(s.sessions, s.sessionClient)(s.withCallerRole(next)))
	}
}

// withCallerRole records the role a signed-in caller has when a write is
// admitted, for the user store to compare when it makes the change.
func (s *Server) withCallerRole(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		caller, ok := users.CallerFromContext(r.Context())
		if ok && caller.Username != "" && r.Method != http.MethodGet && r.Method != http.MethodHead {
			caller.Role, _ = s.callerRole(r) // none is refused by the store
			r = r.WithContext(users.WithCaller(r.Context(), caller))
		}
		next.ServeHTTP(w, r)
	})
}

// scopeGate is the Route.Scope hook. A scope is the minimum role for a
// route's state-changing methods, roles.Operator or roles.Admin: writeGated
// lets safe methods through and requires that role or above for the rest.
func (s *Server) scopeGate(scope string) route.Middleware {
	if scope != roles.Operator && scope != roles.Admin {
		panic(fmt.Sprintf("route scope %q: only %q and %q are supported", scope, roles.Operator, roles.Admin))
	}
	return func(next http.Handler) http.Handler {
		return s.writeGated(scope, next.ServeHTTP)
	}
}

// featureGate is the Route.Feature hook: the route answers 422 unless the
// active licence includes feature.
func (s *Server) featureGate(feature string) route.Middleware {
	return func(next http.Handler) http.Handler {
		return s.requireFeature(feature, next.ServeHTTP)
	}
}

// csrfSessionKey keys CSRF tokens by the session's access token, the key
// /api/v1/auth/csrf mints under. A personal access token is not an ambient
// credential — a cross-site page cannot set an Authorization header — so a
// PAT-authenticated request has no session to forge and passes (#2450). A
// request with no session passes too: behind Auth it has already been refused,
// and on a pre-session route there is nothing to forge (#2391).
func (s *Server) csrfSessionKey(r *http.Request) (string, bool) {
	if auth.IsAPITokenAuth(r.Context()) {
		return "", false
	}
	return s.sessions.CSRFKey(r)
}
