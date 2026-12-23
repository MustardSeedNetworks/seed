package api

// sso.go is the OpenID Connect sign-in handshake (msn-owner-decisions §33).
// The ceremony — discovery, PKCE, state, nonce and ID-token verification — is
// roots pkg/oidc. Who the verified identity may sign in as is
// internal/identity/sso. This file is the transport between them: the
// handshake cookie, the tier and setup gates, session issuance and the
// redirects back to the UI.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/authlog"
	"github.com/MustardSeedNetworks/roots/pkg/oidc"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/identity/sso"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

const (
	// featureSSO is the licence feature single sign-on needs (Pro).
	featureSSO = "sso"

	// ssoHandshakeCookie binds a ceremony to the browser that began it. Its
	// value is "<provider id>:<state>"; pkg/oidc holds the rest server-side.
	ssoHandshakeCookie = "sso_handshake"

	// ssoCookiePath scopes the handshake cookie to the routes that read it.
	// A browser sends a cookie only under its Path (#3253).
	ssoCookiePath = APIVersionPrefix + "/sso"

	// ssoExchangeTimeout bounds the code exchange and key fetch.
	ssoExchangeTimeout = 30 * time.Second

	// ssoSignInFailed is what the UI shows for any refused sign-in. The log
	// carries the reason; the browser is not told which check failed.
	ssoSignInFailed = "Single sign-on did not sign you in. Ask an administrator to check your access."
)

// ssoProvider is one configured provider, ready to sign in through.
type ssoProvider struct {
	id          string
	displayName string
	rp          *oidc.Provider
	mapping     []sso.Mapping
}

// ssoRegistry holds the providers built from config. Settings writes replace
// it whole, which also drops any ceremony in flight against the old ones.
type ssoRegistry struct {
	mu        sync.RWMutex
	providers map[string]*ssoProvider
}

func (r *ssoRegistry) get(id string) (*ssoProvider, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.providers[id]
	return p, ok
}

func (r *ssoRegistry) list() []*ssoProvider {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*ssoProvider, 0, len(r.providers))
	for _, p := range r.providers {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].id < out[j].id })
	return out
}

func (r *ssoRegistry) replace(providers map[string]*ssoProvider) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.providers = providers
}

// initSSOProviders builds the registry from the enabled providers in config.
// pkg/oidc makes no network call here: discovery waits for the first sign-in,
// so an air-gapped install with a provider configured stays offline. A
// provider that cannot be built is logged and left off the sign-in page.
func (s *Server) initSSOProviders() {
	s.config.RLock()
	configured := append([]config.SSOProviderConfig(nil), s.config.Auth.SSO.Providers...)
	s.config.RUnlock()

	built := make(map[string]*ssoProvider, len(configured))
	for _, pc := range configured {
		if !pc.Enabled {
			continue
		}
		p, err := s.buildSSOProvider(pc)
		if err != nil {
			logging.GetLogger().Warn("single sign-on provider not loaded", "provider", pc.ID, "error", err)
			continue
		}
		built[pc.ID] = p
	}
	s.ssoProviders.replace(built)
}

func (s *Server) buildSSOProvider(pc config.SSOProviderConfig) (*ssoProvider, error) {
	secret, err := s.decryptConfigSecret(pc.ClientSecret)
	if err != nil {
		return nil, err
	}
	rp, err := oidc.New(oidc.Config{
		Issuer:       pc.Issuer,
		ClientID:     pc.ClientID,
		ClientSecret: secret,
		RedirectURL:  pc.RedirectURL,
		Scopes:       pc.Scopes,
		GroupsClaim:  pc.GroupsClaim,
		HTTPClient:   s.ssoHTTPClient,
	})
	if err != nil {
		return nil, err
	}
	mapping := make([]sso.Mapping, 0, len(pc.RoleMap))
	for _, m := range pc.RoleMap {
		mapping = append(mapping, sso.Mapping{Group: m.Group, Role: m.Role})
	}
	name := pc.DisplayName
	if name == "" {
		name = pc.ID
	}
	return &ssoProvider{id: pc.ID, displayName: name, rp: rp, mapping: mapping}, nil
}

// decryptConfigSecret returns keyring ciphertext from config as plaintext.
func (s *Server) decryptConfigSecret(stored string) (string, error) {
	if stored == "" {
		return "", nil
	}
	keyring, err := s.config.CredentialKeyring()
	if err != nil {
		return "", err
	}
	return keyring.DecryptValue(stored)
}

// SSOProviderEntry is one button on the sign-in page.
type SSOProviderEntry struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
}

// SSOProvidersResponse lists the providers the sign-in page offers.
type SSOProvidersResponse struct {
	Providers []SSOProviderEntry `json:"providers"`
}

// handleSSOProviders lists the sign-in buttons. Without the sso feature there
// are none: single sign-on is Pro, and local sign-in is always there.
func (s *Server) handleSSOProviders(w http.ResponseWriter, r *http.Request) {
	out := SSOProvidersResponse{Providers: []SSOProviderEntry{}}
	if s.hasFeature(featureSSO) {
		for _, p := range s.ssoProviders.list() {
			out.Providers = append(out.Providers, SSOProviderEntry{ID: p.id, DisplayName: p.displayName})
		}
	}
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, out)
}

// ssoGate is what login and callback both check before doing anything: the
// tier, setup, and the sign-in lockout the password form shares.
func (s *Server) ssoGate(w http.ResponseWriter, r *http.Request, logger *slog.Logger) bool {
	switch {
	case !s.hasFeature(featureSSO):
		s.redirectWithError(w, r, "Single sign-on needs a Pro license. Sign in with your password.")
	case s.setupRequired():
		// SSO never bootstraps the first admin: until setup has created the
		// local admin, nobody could have mapped or linked an identity.
		logger.WarnContext(r.Context(), "SSO sign-in refused: setup not complete", "event", "auth.sso.setup_required")
		s.redirectWithError(w, r, "Complete setup first: create the local admin account before signing in with SSO.")
	case !s.loginRateLimiter().Peek(s.proxies.ClientIP(r)).Allowed:
		logger.WarnContext(r.Context(), "SSO sign-in blocked due to rate limiting", "event", "auth.login.blocked")
		s.redirectWithError(w, r, "Too many failed sign-ins. Wait a few minutes and try again.")
	default:
		return true
	}
	return false
}

// handleSSOLogin starts a ceremony and sends the browser to the provider.
func (s *Server) handleSSOLogin(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	if !s.ssoGate(w, r, logger) {
		return
	}
	// The provider is chosen from the configured list by equality, so no
	// value from this request flows into the redirect below.
	want := r.URL.Query().Get("provider")
	var p *ssoProvider
	for _, candidate := range s.ssoProviders.list() {
		if candidate.id == want {
			p = candidate
			break
		}
	}
	if p == nil {
		writeErr(w, r, apierr.Invalid("provider", "Unknown single sign-on provider.",
			"Use a provider listed on the sign-in page, or ask an admin to configure single sign-on."))
		return
	}
	ceremony, err := p.rp.Begin(r.Context())
	if err == nil {
		err = p.checkAuthURL(ceremony.AuthURL)
	}
	if err != nil {
		logger.ErrorContext(r.Context(), "SSO sign-in could not start", "provider", p.id, "error", err,
			"event", "auth.sso.begin_failed")
		s.redirectWithError(w, r, "Single sign-on could not be started. Try again, or sign in with your password.")
		return
	}
	setSSOHandshakeCookie(w, p.id+":"+ceremony.State, int(time.Until(ceremony.Expires).Seconds()))
	logger.InfoContext(r.Context(), "SSO sign-in started", "provider", p.id, "client_ip", s.proxies.ClientIP(r),
		"event", "auth.sso.initiated")
	// AuthURL is the provider's discovered authorization endpoint, built from
	// operator config, and checkAuthURL has pinned it to the issuer's host.
	http.Redirect(w, r, ceremony.AuthURL, http.StatusSeeOther)
}

// errAuthURLOffIssuer: the discovered authorization endpoint is not on the
// issuer's host.
var errAuthURLOffIssuer = errors.New("the authorization endpoint is not on the issuer's https host")

// checkAuthURL refuses an authorization endpoint that is not https on the
// configured issuer's host. The endpoint comes from the provider's discovery
// document; pinning it to the issuer means a tampered or misconfigured
// document cannot send a browser to another site.
func (p *ssoProvider) checkAuthURL(authURL string) error {
	issuer, err := url.Parse(p.rp.Issuer())
	if err != nil {
		return fmt.Errorf("parse the issuer: %w", err)
	}
	u, err := url.Parse(authURL)
	if err != nil {
		return errors.New("the authorization endpoint is not a valid address")
	}
	if u.Scheme != "https" || !strings.EqualFold(u.Host, issuer.Host) {
		return errAuthURLOffIssuer
	}
	return nil
}

// providerErrorCode returns the callback's error parameter when it is one
// of the authorization endpoint's codes (RFC 6749 §4.1.2.1, OpenID Connect
// Core §3.1.2.6), and "unrecognized" otherwise. The parameter is
// attacker-controlled, so only these constants reach the log.
func providerErrorCode(raw string) string {
	for _, code := range [...]string{
		"invalid_request", "unauthorized_client", "access_denied", "unsupported_response_type",
		"invalid_scope", "server_error", "temporarily_unavailable", "interaction_required",
		"login_required", "account_selection_required", "consent_required", "invalid_request_uri",
		"invalid_request_object", "request_not_supported", "request_uri_not_supported",
		"registration_not_supported",
	} {
		if raw == code {
			return code
		}
	}
	return "unrecognized"
}

// handleSSOCallback completes the ceremony, admits the identity and starts a
// session.
func (s *Server) handleSSOCallback(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	q := r.URL.Query()
	// A state the step-up store holds is a re-authentication for a host
	// action: it never starts a session, and a sign-in state never reaches it.
	// It is routed before any exit below so that a failure settles it.
	if e, isStepUp := s.ssoStepUps.pending(q.Get("state")); isStepUp {
		s.completeSSOStepUp(w, r, e, q.Get("state"))
		return
	}
	if !s.ssoGate(w, r, logger) {
		return
	}
	if providerErr := q.Get("error"); providerErr != "" {
		logger.WarnContext(r.Context(), "SSO provider returned an error", "error", providerErrorCode(providerErr),
			"event", "auth.sso.provider_error")
		s.redirectWithError(w, r, "The identity provider did not sign you in.")
		return
	}
	cookie, err := r.Cookie(ssoHandshakeCookie)
	if err != nil {
		s.redirectWithError(w, r, "The sign-in took too long or was started in another browser. Try again.")
		return
	}
	id, boundState, _ := strings.Cut(cookie.Value, ":")
	p, ok := s.ssoProviders.get(id)
	if !ok {
		s.redirectWithError(w, r, "That single sign-on provider is no longer configured.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), ssoExchangeTimeout)
	defer cancel()
	identity, err := p.rp.Complete(ctx, boundState, q.Get("state"), q.Get("code"))
	if err != nil {
		logger.WarnContext(r.Context(), "SSO sign-in failed verification", "provider", p.id, "error", err,
			"event", "auth.sso.verify_failed")
		s.refuseSSO(w, r, authlog.ReasonCredentials)
		return
	}

	user, err := s.identitySSO.Admit(r.Context(), sso.Identity{
		Issuer: identity.Issuer, Subject: identity.Subject,
		Email: identity.Email, DisplayName: identity.Name, Groups: identity.Groups,
	}, p.mapping)
	if err != nil {
		s.ssoAdmitFailed(w, r, logger, p.id, err)
		return
	}
	// Before the session: removing a factor ends every session the account has.
	if user.AuthProvider == sso.AuthProviderOIDC {
		if err = s.removeFactors(r, user); err != nil {
			logger.ErrorContext(r.Context(), "SSO account's second factors could not be removed",
				"username", user.Username, "error", err)
			s.redirectWithError(w, r, "Could not sign you in. Contact your administrator.")
			return
		}
	}
	if _, err = s.openSession(w, user.Username); err != nil {
		logger.ErrorContext(r.Context(), "SSO session could not be issued", "username", user.Username, "error", err)
		s.redirectWithError(w, r, "Failed to create session.")
		return
	}
	clearSSOHandshakeCookie(w)
	authlog.Succeeded(r.Context(), logger.With("factor", "sso", "provider", p.id, "role", user.Role), r,
		authlog.EventLogin, s.proxies.ClientIP(r), user.Username)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// ssoAdmitFailed maps an admission refusal to the log and the redirect.
func (s *Server) ssoAdmitFailed(
	w http.ResponseWriter,
	r *http.Request,
	logger *slog.Logger,
	provider string,
	err error,
) {
	switch {
	case errors.Is(err, sso.ErrNotAdmitted), errors.Is(err, users.ErrLastAdmin):
		logger.WarnContext(r.Context(), "SSO sign-in refused: no group maps to a role", "provider", provider,
			"error", err)
		s.refuseSSO(w, r, authlog.ReasonRole)
	case errors.Is(err, sso.ErrDisabled):
		s.refuseSSO(w, r, authlog.ReasonLocked)
	case errors.Is(err, sso.ErrUnavailable):
		s.redirectWithError(w, r, "User store unavailable.")
	default:
		logger.ErrorContext(r.Context(), "SSO sign-in could not be admitted", "provider", provider, "error", err)
		s.redirectWithError(w, r, "Could not sign you in. Contact your administrator.")
	}
}

// refuseSSO records a refused sign-in against the same lockout the password
// form uses, and tells the browser only that it was refused.
func (s *Server) refuseSSO(w http.ResponseWriter, r *http.Request, reason authlog.Reason) {
	clientIP := s.proxies.ClientIP(r)
	s.loginRateLimiter().Allow(clientIP)
	authlog.Forbidden(r.Context(), logging.FromContext(r.Context()), r, reason, clientIP, "")
	s.redirectWithError(w, r, ssoSignInFailed)
}

// redirectWithError sends the browser to the UI root with a message. The
// target is always this app's root, never a URL from the request.
func (s *Server) redirectWithError(w http.ResponseWriter, r *http.Request, msg string) {
	clearSSOHandshakeCookie(w)
	target := (&url.URL{Path: "/", RawQuery: url.Values{"sso_error": []string{msg}}.Encode()}).String()
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func setSSOHandshakeCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     ssoHandshakeCookie,
		Value:    value,
		Path:     ssoCookiePath,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   true,
		// Lax, not Strict: the callback is a top-level navigation from the
		// identity provider's origin, which Strict would strip the cookie from.
		SameSite: http.SameSiteLaxMode,
	})
}

func clearSSOHandshakeCookie(w http.ResponseWriter) {
	setSSOHandshakeCookie(w, "", -1)
}
