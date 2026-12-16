package api

// Trusted proxies. X-Forwarded-For can be set by any client, so seed keys
// security decisions on the TCP peer unless the peer is a proxy the operator
// named:
//
//	seed serve --trusted-proxies 127.0.0.1,10.0.0.0/8
//
// Behind nginx:
//
//	location / {
//	    proxy_pass https://localhost:8443;
//	    proxy_ssl_trusted_certificate /etc/nginx/seed-ca.crt;
//	    proxy_ssl_verify on;
//	    proxy_ssl_server_name on;
//	    proxy_ssl_name localhost;
//	    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
//	    proxy_set_header X-Real-IP $remote_addr;
//	}
//
// The trusted certificate must be Seed's self-signed certificate or the CA
// that issued the operator-provided certificate. Disabling proxy_ssl_verify is
// suitable only for an isolated development environment.

import (
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"
	"github.com/MustardSeedNetworks/foundation/pkg/ratelimit"

	"github.com/MustardSeedNetworks/seed/internal/i18n"
)

// Rate limiting policy. The mechanism is foundation pkg/ratelimit (ADR 0007);
// these are seed's numbers.
const (
	// defaultLoginMaxAttempts failed sign-ins per client per loginWindow.
	// Once spent, one more attempt is earned every loginWindow/attempts.
	defaultLoginMaxAttempts = 5
	loginWindow             = 15 * time.Minute

	// loginMaxAttemptsEnv overrides defaultLoginMaxAttempts with a positive
	// integer. It is the documented escape hatch for E2E runs that drive the
	// real auth flow more than five times per window (auth-complete.spec.ts
	// covers XSS, SQLi, brute force and lockout and burns the default budget
	// before the rest of the suite runs).
	loginMaxAttemptsEnv = "SEED_LOGIN_MAX_ATTEMPTS"

	// Expensive endpoints (scans, exports): requests per client per minute.
	endpointMaxRequests = 5
	endpointWindow      = time.Minute

	// Single sign-on starts per client per minute. Each start holds one of
	// pkg/oidc's MaxCeremonies for up to ten minutes, so this keeps one client
	// from filling them; it is looser than endpointMaxRequests because a
	// whole office can sign in from behind one NAT address.
	ssoMaxStarts = 20
	ssoWindow    = time.Minute

	// Single sign-on step-up reads (method, claim) per client per minute.
	// The dialog claims every 2 s while the provider is open, 30 a minute,
	// so this leaves room for two dialogs behind one address.
	stepUpSSOMaxReads = 60
	stepUpSSOWindow   = time.Minute
)

// newLoginLimiter returns the per-client sign-in limiter. It charges only
// failures: callers Peek before an attempt, Allow after a failure and Reset
// after a success.
func newLoginLimiter() *ratelimit.Limiter {
	return ratelimit.New(ratelimit.Config{Limit: loginMaxAttempts(), Window: loginWindow})
}

func loginMaxAttempts() int {
	if n, err := strconv.Atoi(os.Getenv(loginMaxAttemptsEnv)); err == nil && n > 0 {
		return n
	}
	return defaultLoginMaxAttempts
}

// loginPause is how long a client waits for its next attempt once the
// budget is spent.
func loginPause() time.Duration {
	return loginWindow / time.Duration(loginMaxAttempts())
}

// newSSOLimiter returns the per-client limiter on starting a single sign-on.
func newSSOLimiter() *ratelimit.Limiter {
	return ratelimit.New(ratelimit.Config{Limit: ssoMaxStarts, Window: ssoWindow})
}

// newStepUpSSOLimiter returns the per-client limiter on the SSO step-up's
// method and claim routes.
func newStepUpSSOLimiter() *ratelimit.Limiter {
	return ratelimit.New(ratelimit.Config{Limit: stepUpSSOMaxReads, Window: stepUpSSOWindow})
}

// ssoRateLimit is the Route.Limiter middleware for /sso/login and the SSO
// step-up's start.
func (s *Server) ssoRateLimit(next http.Handler) http.Handler {
	return rateLimitedBy(s.ssoLimiter, s.getClientIP)(next)
}

// stepUpSSORateLimit is the Route.Limiter middleware for the SSO step-up's
// method and claim routes.
func (s *Server) stepUpSSORateLimit(next http.Handler) http.Handler {
	return rateLimitedBy(s.stepUpSSOLimiter, s.getClientIP)(next)
}

// rateLimitedBy answers 429 with Retry-After once l refuses the client.
func rateLimitedBy(l *ratelimit.Limiter, clientIP func(*http.Request) string) func(http.Handler) http.Handler {
	return l.Middleware(clientIP,
		func(w http.ResponseWriter, r *http.Request, d ratelimit.Decision) {
			localizer := i18n.FromRequest(r)
			writeErr(w, r, apierr.New(
				apierr.RateLimited,
				localizer.T("errors.api.rateLimitExceeded"),
				localizer.T("errors.api.rateLimitExceededHint"),
			).WithRetryAfter(d.RetryAfter))
		})
}

// newEndpointLimiter returns the per-client limiter for expensive endpoints
// (fixes #530).
func newEndpointLimiter() *ratelimit.Limiter {
	return ratelimit.New(ratelimit.Config{Limit: endpointMaxRequests, Window: endpointWindow})
}

// endpointRateLimit is the Route.Limiter middleware for expensive endpoints.
func (s *Server) endpointRateLimit(next http.Handler) http.Handler {
	return s.endpointRateLimiter().Middleware(s.getClientIP,
		func(w http.ResponseWriter, r *http.Request, d ratelimit.Decision) {
			localizer := i18n.FromRequest(r)
			writeErr(w, r, apierr.New(
				apierr.RateLimited,
				localizer.T("errors.api.rateLimitExceeded"),
				localizer.T("errors.api.rateLimitExceededHint"),
			).WithRetryAfter(d.RetryAfter))
		})(next)
}

// getClientIP is the client address security decisions key on: the TCP
// peer, or the X-Forwarded-For client when the peer is a --trusted-proxies
// hop.
func (s *Server) getClientIP(r *http.Request) string {
	return s.trustedProxies().ClientIP(r)
}

// peerIP is the TCP peer address, for log fields in code without a Server.
func peerIP(r *http.Request) string {
	return ratelimit.TrustedProxies{}.ClientIP(r)
}
