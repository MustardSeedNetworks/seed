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
// window then claims the mark. Access tokens last 15 minutes and the session
// key derives from the token, so a refresh during the round trip changes it:
// the mark is bound instead to the account and to a claim secret that only the
// starting page holds. It never travels in a URL, unlike state.
//
//	POST /auth/step-up/sso         begin: auth URL, state and claim secret
//	GET  /sso/callback             the provider answers; the mark is set or failed
//	POST /auth/step-up/sso/claim   the same account, with the secret, spends it

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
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

// ssoStepUpClaimWindow is how long a verified mark stays claimable. The
// dialog claims it within seconds; a longer window only helps a thief.
const ssoStepUpClaimWindow = 2 * time.Minute

// claimSecretBytes is the claim secret's entropy: 256 bits.
const claimSecretBytes = 32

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
	// ClaimSecret proves to /claim that the caller is the page that began
	// the step-up. Keep it in memory; never put it in a URL.
	ClaimSecret string `json:"claimSecret"`
}

// StepUpSSOClaimRequest names the step-up to claim.
type StepUpSSOClaimRequest struct {
	State       string `json:"state"       validate:"required"`
	ClaimSecret string `json:"claimSecret" validate:"required"`
}

var (
	// errPasswordAccount: the account has a password and confirms with it.
	errPasswordAccount  = errors.New("the account confirms with its password")
	errSSOStepUpPending = errors.New("the identity provider has not answered yet")
	errSSOStepUpFailed  = errors.New("the identity provider did not confirm this user")
)

// ssoStepUp is one re-authentication in flight, bound to the account that
// began it, the page holding its claim secret, and the identity the account
// holds at its provider.
type ssoStepUp struct {
	providerID string
	username   string
	secretHash [sha256.Size]byte
	issuer     string
	subject    string
	expires    time.Time
	verified   bool
	failed     bool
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

// settle records the provider's answer. Either answer stays readable for
// ssoStepUpClaimWindow, so the dialog learns a failure too.
func (st *ssoStepUpStore) settle(state string, ok bool, now time.Time) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if e, found := st.byState[state]; found {
		e.verified, e.failed = ok, !ok
		e.expires = now.Add(ssoStepUpClaimWindow)
	}
}

// claim spends the step-up for state if username began it and secret is its
// claim secret. A mismatch leaves the entry alone, so a guess cannot cancel
// someone else's step-up; a pending one stays so the dialog can ask again.
func (st *ssoStepUpStore) claim(state, username, secret string, now time.Time) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	e, ok := st.byState[state]
	got := sha256.Sum256([]byte(secret))
	if !ok || e.username != username || subtle.ConstantTimeCompare(got[:], e.secretHash[:]) != 1 ||
		!now.Before(e.expires) {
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
	secret := make([]byte, claimSecretBytes)
	_, _ = rand.Read(secret) // crypto/rand.Read never returns an error
	claimSecret := base64.RawURLEncoding.EncodeToString(secret)
	ceremony, err := p.rp.BeginReauth(r.Context(), stepup.Lifetime)
	if err == nil {
		err = p.checkAuthURL(ceremony.AuthURL)
	}
	if err == nil {
		err = s.ssoStepUps.begin(ceremony.State, ssoStepUp{
			providerID: p.id, username: claims.Username, secretHash: sha256.Sum256([]byte(claimSecret)),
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
		StepUpSSOStartResponse{AuthURL: ceremony.AuthURL, State: ceremony.State, ClaimSecret: claimSecret},
	)
}

// completeSSOStepUp finishes a re-authentication the callback routed here by
// its state. It never starts a session. Every way the callback can fail
// settles the step-up as failed, so the dialog stops waiting; only Complete,
// against the state the handshake cookie bound, can verify it. The popup is
// sent to the UI root, which closes it; the original window learns the
// outcome by claiming.
func (s *Server) completeSSOStepUp(w http.ResponseWriter, r *http.Request, e ssoStepUp, state string) {
	logger := logging.FromContext(r.Context())
	clientIP := s.proxies.ClientIP(r)
	err := s.verifySSOStepUp(r, e, state)
	if err != nil {
		logger.WarnContext(r.Context(), "SSO step-up failed verification", "provider", e.providerID,
			"username", e.username, "error", err, "event", "auth.stepup.sso_failed")
		authlog.Forbidden(r.Context(), logger, r, authlog.ReasonCredentials, clientIP, e.username)
	}
	s.ssoStepUps.settle(state, err == nil, time.Now())
	clearSSOHandshakeCookie(w)
	outcome := "done"
	if err != nil {
		outcome = "failed"
	} else {
		logger.InfoContext(r.Context(), "Identity provider re-confirmed the user for a host action",
			"provider", e.providerID, "username", e.username, "event", "auth.stepup.sso_verified")
	}
	target := (&url.URL{Path: "/", RawQuery: url.Values{"sso_step_up": []string{outcome}}.Encode()}).String()
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// verifySSOStepUp checks the provider's answer for e. A provider that
// ignored prompt=login is not a guess at someone's password, so only another
// identity answering is charged to the sign-in limiter.
func (s *Server) verifySSOStepUp(r *http.Request, e ssoStepUp, state string) error {
	q := r.URL.Query()
	if providerErr := q.Get("error"); providerErr != "" {
		return fmt.Errorf("the identity provider answered %s", providerErrorCode(providerErr))
	}
	if !s.hasFeature(featureSSO) {
		return errors.New("single sign-on is not licensed")
	}
	if !s.loginRateLimiter().Peek(s.proxies.ClientIP(r)).Allowed {
		return errors.New("too many failed sign-ins from this address")
	}
	cookie, err := r.Cookie(ssoHandshakeCookie)
	if err != nil || cookie.Value != e.providerID+":"+state {
		return errors.New("the handshake cookie does not match the step-up")
	}
	p, ok := s.ssoProviders.get(e.providerID)
	if !ok {
		return errors.New("the provider is no longer configured")
	}
	ctx, cancel := context.WithTimeout(r.Context(), ssoExchangeTimeout)
	defer cancel()
	identity, err := p.rp.Complete(ctx, state, q.Get("state"), q.Get("code"))
	if err != nil {
		return err
	}
	if identity.Issuer != e.issuer || identity.Subject != e.subject {
		s.loginRateLimiter().Allow(s.proxies.ClientIP(r))
		return errors.New("another identity answered")
	}
	return nil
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
		return s.ssoStepUps.claim(req.State, claims.Username, req.ClaimSecret, time.Now())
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
