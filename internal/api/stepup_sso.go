package api

// Step-up for single sign-on accounts (ADR 0036, owner decision on #4159).
// An account single sign-on created has no password, so it re-confirms at
// its identity provider instead: pkg/oidc's BeginReauth sends prompt=login
// and max_age, and refuses an ID token whose auth_time is missing, predates
// the request, or is older than stepup.Lifetime.
//
// The browser runs the provider round trip in a popup. Session cookies are
// SameSite=Strict, so the callback arrives without the session: it can only
// mark the step-up verified, never mint a token. The dialog in the original
// window then claims the mark with its session, and only that session can.
//
//	POST /auth/step-up/sso         begin: auth URL + state, bound to the session
//	GET  /sso/callback             the provider answers; the mark is set or failed
//	POST /auth/step-up/sso/claim   the same session spends the mark for a token

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"
	"github.com/MustardSeedNetworks/foundation/pkg/authlog"
	"github.com/MustardSeedNetworks/foundation/pkg/oidc"
	"github.com/MustardSeedNetworks/foundation/pkg/stepup"

	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/identity/sso"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// maxSSOStepUps bounds the step-ups in flight, as pkg/oidc bounds ceremonies.
const maxSSOStepUps = 256

const (
	stepUpMethodLocal = "password"
	stepUpMethodSSO   = "sso"
)

// StepUpMethodResponse tells the dialog how the caller confirms a host action.
type StepUpMethodResponse struct {
	// Method is "password", or "sso" for an account single sign-on created.
	Method string `json:"method"`
	// Provider is the identity provider's display name when Method is "sso".
	Provider string `json:"provider,omitempty"`
}

// StepUpSSOStartResponse starts a re-authentication at the identity provider.
type StepUpSSOStartResponse struct {
	AuthURL string `json:"authUrl"`
	State   string `json:"state"`
}

// StepUpSSOClaimRequest names the step-up to claim.
type StepUpSSOClaimRequest struct {
	State string `json:"state" validate:"required"`
}

var (
	// errPasswordAccount: the account has a password and confirms with it.
	errPasswordAccount  = errors.New("the account confirms with its password")
	errSSOStepUpPending = errors.New("the identity provider has not answered yet")
	errSSOStepUpFailed  = errors.New("the identity provider did not confirm this user")
)

// ssoStepUp is one re-authentication in flight, bound to the session that
// began it and to the identity that account holds.
type ssoStepUp struct {
	sessionID string
	username  string
	issuer    string
	subject   string
	expires   time.Time
	verified  bool
	failed    bool
}

// ssoStepUpStore holds the step-ups in flight, keyed by ceremony state.
type ssoStepUpStore struct {
	mu      sync.Mutex
	byState map[string]*ssoStepUp
}

func (st *ssoStepUpStore) begin(state string, e ssoStepUp, now time.Time) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	for k, v := range st.byState {
		if !now.Before(v.expires) {
			delete(st.byState, k)
		}
	}
	if len(st.byState) >= maxSSOStepUps {
		return oidc.ErrTooManyCeremonies
	}
	if st.byState == nil {
		st.byState = map[string]*ssoStepUp{}
	}
	st.byState[state] = &e
	return nil
}

// pending returns a copy of the unanswered step-up for state, if any. The
// callback routes on it: a state it holds is never a sign-in.
func (st *ssoStepUpStore) pending(state string) (ssoStepUp, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	e, ok := st.byState[state]
	if !ok || e.verified || e.failed {
		return ssoStepUp{}, false
	}
	return *e, true
}

// settle records the provider's answer. A verified mark stays claimable for
// stepup.Lifetime.
func (st *ssoStepUpStore) settle(state string, ok bool, now time.Time) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if e, found := st.byState[state]; found {
		e.verified, e.failed = ok, !ok
		if ok {
			e.expires = now.Add(stepup.Lifetime)
		}
	}
}

// claim spends the step-up for state if sessionID began it. A pending one is
// left in place so the dialog can ask again.
func (st *ssoStepUpStore) claim(state, sessionID string, now time.Time) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	e, ok := st.byState[state]
	if !ok || e.sessionID != sessionID || !now.Before(e.expires) {
		return errSSOStepUpFailed
	}
	if !e.verified && !e.failed {
		return errSSOStepUpPending
	}
	delete(st.byState, state)
	if e.failed {
		return errSSOStepUpFailed
	}
	return nil
}

// ssoAccount returns the account behind username when single sign-on
// created it, and errPasswordAccount when it has a password.
func (s *Server) ssoAccount(ctx context.Context, username string) (*users.User, error) {
	if s.identityUsers == nil {
		return nil, errPasswordAccount
	}
	u, err := s.identityUsers.Get(ctx, username)
	if err != nil {
		return nil, err
	}
	if u.AuthProvider != sso.AuthProviderOIDC {
		return nil, errPasswordAccount
	}
	return u, nil
}

// ssoProviderFor returns the configured provider that issued an account's
// identity.
func (s *Server) ssoProviderFor(issuer string) (*ssoProvider, bool) {
	for _, p := range s.ssoProviders.list() {
		if p.rp.Issuer() == issuer {
			return p, true
		}
	}
	return nil, false
}

// handleStepUpMethod tells the dialog whether to ask for a password or send
// the user to their identity provider.
func (s *Server) handleStepUpMethod(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	claims, err := stepUpClaims(r)
	if err != nil {
		s.refuseStepUp(w, r, stepup.ErrBrowserOnly)
		return
	}
	resp := StepUpMethodResponse{Method: stepUpMethodLocal}
	account, err := s.ssoAccount(r.Context(), claims.Username)
	switch {
	case errors.Is(err, errPasswordAccount):
	case err != nil:
		writeErr(w, r, localErr(r, apierr.Unavailable, "errors.stepUp.unavailable", ""))
		return
	default:
		resp.Method = stepUpMethodSSO
		if p, ok := s.ssoProviderFor(account.OIDCIssuer); ok {
			resp.Provider = p.displayName
		}
	}
	apierr.WriteJSON(w, r, logger, http.StatusOK, resp)
}

// handleStepUpSSOStart begins a re-authentication for the caller's own
// identity and binds it to the caller's session.
func (s *Server) handleStepUpSSOStart(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	claims, err := stepUpClaims(r)
	if err != nil {
		s.refuseStepUp(w, r, stepup.ErrBrowserOnly)
		return
	}
	if !s.hasFeature(featureSSO) {
		writeErr(w, r, localErr(r, apierr.PermissionDenied,
			"errors.stepUp.ssoUnavailable", "errors.stepUp.ssoUnavailableHint"))
		return
	}
	account, err := s.ssoAccount(r.Context(), claims.Username)
	switch {
	case errors.Is(err, errPasswordAccount):
		writeErr(w, r, localErr(r, apierr.Conflict, "errors.stepUp.usePassword", ""))
		return
	case err != nil:
		writeErr(w, r, localErr(r, apierr.Unavailable, "errors.stepUp.unavailable", ""))
		return
	}
	p, ok := s.ssoProviderFor(account.OIDCIssuer)
	if !ok {
		writeErr(w, r, localErr(r, apierr.PermissionDenied,
			"errors.stepUp.ssoUnavailable", "errors.stepUp.ssoUnavailableHint"))
		return
	}
	ceremony, err := p.rp.BeginReauth(r.Context(), stepup.Lifetime)
	if err == nil {
		err = s.ssoStepUps.begin(ceremony.State, ssoStepUp{
			sessionID: claims.SessionID, username: claims.Username,
			issuer: account.OIDCIssuer, subject: account.ExternalID, expires: ceremony.Expires,
		}, time.Now())
	}
	if err != nil {
		logger.ErrorContext(r.Context(), "SSO step-up could not start", "provider", p.id, "error", err,
			"event", "auth.stepup.sso_begin_failed")
		writeErr(
			w,
			r,
			localErr(r, apierr.Unavailable, "errors.stepUp.ssoUnavailable", "errors.stepUp.ssoUnavailableHint"),
		)
		return
	}
	setSSOHandshakeCookie(w, p.id+":"+ceremony.State, int(time.Until(ceremony.Expires).Seconds()))
	logger.InfoContext(r.Context(), "SSO step-up started", "provider", p.id, "username", claims.Username,
		"event", "auth.stepup.sso_initiated")
	apierr.WriteJSON(
		w,
		r,
		logger,
		http.StatusOK,
		StepUpSSOStartResponse{AuthURL: ceremony.AuthURL, State: ceremony.State},
	)
}

// completeSSOStepUp finishes a re-authentication the callback routed here.
// It never starts a session. The popup is sent to the UI root, which closes
// it; the original window learns the outcome by claiming.
func (s *Server) completeSSOStepUp(w http.ResponseWriter, r *http.Request, p *ssoProvider, e ssoStepUp, state string) {
	logger := logging.FromContext(r.Context())
	clientIP := s.getClientIP(r)
	ctx, cancel := context.WithTimeout(r.Context(), ssoExchangeTimeout)
	defer cancel()
	q := r.URL.Query()
	identity, err := p.rp.Complete(ctx, state, q.Get("state"), q.Get("code"))
	switch {
	case err != nil:
		// A provider that ignored prompt=login is not a guess at someone's
		// password: it is logged, not charged to the sign-in limiter.
		logger.WarnContext(r.Context(), "SSO step-up failed verification", "provider", p.id,
			"username", e.username, "error", err, "event", "auth.stepup.sso_failed")
		authlog.Forbidden(r.Context(), logger, r, authlog.ReasonCredentials, clientIP, e.username)
	case identity.Issuer != e.issuer || identity.Subject != e.subject:
		// Another identity at the same provider cannot confirm this account.
		s.loginRateLimiter().Allow(clientIP)
		logger.WarnContext(r.Context(), "SSO step-up answered by another identity", "provider", p.id,
			"username", e.username, "event", "auth.stepup.sso_failed")
		authlog.Forbidden(r.Context(), logger, r, authlog.ReasonCredentials, clientIP, e.username)
		err = errSSOStepUpFailed
	}
	s.ssoStepUps.settle(state, err == nil, time.Now())
	clearSSOHandshakeCookie(w)
	outcome := "done"
	if err != nil {
		outcome = "failed"
	} else {
		logger.InfoContext(r.Context(), "Identity provider re-confirmed the user for a host action",
			"provider", p.id, "username", e.username, "event", "auth.stepup.sso_verified")
	}
	target := (&url.URL{Path: "/", RawQuery: url.Values{"sso_step_up": []string{outcome}}.Encode()}).String()
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// handleStepUpSSOClaim spends a verified re-authentication for a step-up
// token. Only the session that began it can; a pending one answers 409 so
// the dialog asks again.
func (s *Server) handleStepUpSSOClaim(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	var req StepUpSSOClaimRequest
	if !decodeJSONStrictLocalizedWith(w, r, &req, MaxBodySizeAuth, logger, i18n.FromRequest(r)) {
		return
	}
	claims, err := stepUpClaims(r)
	if err != nil {
		s.refuseStepUp(w, r, stepup.ErrBrowserOnly)
		return
	}
	token, expires, err := s.stepUps.GrantVerified(r.Context(), claims, func(context.Context) error {
		return s.ssoStepUps.claim(req.State, claims.SessionID, time.Now())
	})
	switch {
	case err == nil:
		logger.InfoContext(r.Context(), "Step-up granted after re-authentication at the identity provider",
			"username", claims.Username, "event", "auth.stepup.granted")
		apierr.WriteJSON(w, r, logger, http.StatusOK, StepUpResponse{
			Token: token, ExpiresAt: expires.UTC().Format(time.RFC3339),
		})
	case errors.Is(err, errSSOStepUpPending):
		writeErr(w, r, localErr(r, apierr.Conflict, "errors.stepUp.ssoPending", ""))
	case errors.Is(err, stepup.ErrBrowserOnly):
		s.refuseStepUp(w, r, err)
	default:
		writeErr(w, r, localErr(r, apierr.PermissionDenied, "errors.stepUp.ssoFailed", "errors.stepUp.ssoFailedHint"))
	}
}
