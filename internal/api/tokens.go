// SPDX-License-Identifier: BUSL-1.1

package api

// tokens.go implements the personal-access-token surface added in Phase D-2 of
// LICENSE_STRATEGY: API tokens for programmatic access (scripts, monitoring,
// CI). Minting requires the Pro tier; listing / revoking is available to any
// authenticated user for their own tokens.
//
// All token-store access goes through s.identityTokens (the use-case,
// ADR-0024), including the PAT authentication seam (apiTokenMiddleware, wired
// in server_lifecycle.go), which keeps its policy here and reads the store
// through tokens.Service.Resolve.

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/authlog"
	fnd "github.com/MustardSeedNetworks/roots/pkg/license"
	"github.com/MustardSeedNetworks/roots/pkg/ratelimit"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/tokens"
	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// patRejectedHint is the next step for every refused personal-access token.
const patRejectedHint = "Check the token was copied in full, or mint a new one and send it as `Authorization: Bearer <token>`."

// MintTokenRequest is the body of POST /api/v1/tokens. Scope is the
// optional per-token role cap (#1255): "viewer", the default when it is
// omitted, "operator" or "admin" caps the effective role at
// min(owner.role, scope). A scope above the
// owner's role is rejected up front so the UI surfaces a clear error
// rather than minting a token that silently downgrades.
type MintTokenRequest struct {
	Name  string `json:"name"`
	Scope string `json:"scope,omitempty"`
}

// MintTokenResponse is returned by POST /api/v1/tokens. The Token
// field contains the plaintext value and is shown ONLY at creation —
// it is never persisted in plaintext form.
type MintTokenResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Token     string    `json:"token"`
	Prefix    string    `json:"prefix"`
	CreatedAt time.Time `json:"createdAt"`
	// Scope is the token's role cap (#1255).
	Scope string `json:"scope"`
}

// TokenListItem is a sanitized projection of tokens.Record for the
// list endpoint — never contains the plaintext token or the hash.
type TokenListItem struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Prefix     string    `json:"prefix"`
	CreatedAt  time.Time `json:"createdAt"`
	LastUsedAt time.Time `json:"lastUsedAt,omitzero"`
	RevokedAt  time.Time `json:"revokedAt,omitzero"`
	// Scope is the per-token role cap (#1255), empty for a token made before
	// every token had one, which no longer works. Surfaced so the UI can show "viewer" / "operator" /
	// "admin" badges next to each token.
	Scope string `json:"scope,omitempty"`
}

// LicenseStatusResponse is returned by GET /api/v1/license. It tells
// the UI which tier is active, whether features should be exposed,
// and how much trial time (if any) remains.
type LicenseStatusResponse struct {
	Tier        string `json:"tier"`      // "Free" | "Starter" | "Pro" | "Trial"
	TierValue   int    `json:"tierValue"` // numeric (0=Free, 1=Starter, 2=Pro)
	IsTrialMode bool   `json:"isTrialMode"`
	// TrialDaysLeft is rounded up: 1 is the trial's last 24 hours.
	TrialDaysLeft int  `json:"trialDaysLeft,omitempty"`
	CanMintTokens bool `json:"canMintTokens"` // true iff Tier >= Pro or active trial
	Activated     bool `json:"activated"`
	// ExpiresAt is the end of the license, also of one that has expired.
	ExpiresAt time.Time `json:"expiresAt,omitzero"`
	// ExpiredTier is the edition of a license that has expired.
	ExpiredTier string `json:"expiredTier,omitempty"`
	// DaysLeft is set for the last 30 days of a paid license, 1 on its last.
	DaysLeft int `json:"daysLeft,omitempty"`
	// TrialAvailable is whether to offer the trial: only to an install that
	// has no license key or trial saved.
	TrialAvailable bool `json:"trialAvailable,omitempty"`
	// Features is the effective feature catalogue for the active tier.
	// The UI's <RequireFeature> / <TierGate> read nothing else, so this
	// is the whole licence signal for every gated surface (#2688). Always
	// emitted, empty on Free, so a missing key is a wiring bug and not
	// mistaken for "no features".
	Features []string `json:"features"`
	// Reason says why a licence that is present grants nothing: "expired",
	// "trialExpired", "trialStart" (a trial whose start is missing or in the
	// future), "otherDevice", "withdrawn", "newerVersion" (saved by a newer Seed), or the
	// load status of a file that could not be used. "misplaced" is a file where Seed used to keep it,
	// "missing" none on a host whose last run had one, and "unavailable" a host
	// on which licensing could not start. Absent when the licence is live or
	// there never was one.
	Reason string `json:"reason,omitempty" jsonschema:"enum=unreadable,enum=malformed,enum=unverified,enum=withdrawn,enum=newerVersion,enum=expired,enum=trialExpired,enum=trialStart,enum=otherDevice,enum=misplaced,enum=missing,enum=unavailable"`
	// Fix is the file Reason is about and the command to run on the host. Only
	// an administrator gets it: it names a path.
	Fix *securedir.HostStep `json:"fix,omitempty"`
	// PreviousTier is the last run's edition when this run started below it.
	PreviousTier string `json:"previousTier,omitempty"`
	// HistoryTier is the higher edition whose history is still kept.
	HistoryTier string `json:"historyTier,omitempty"`
	// HistoryUntil is when that history is deleted. Absent while the license
	// cannot be read, which keeps it for as long as that lasts.
	HistoryUntil time.Time `json:"historyUntil,omitzero"`
	// RestartFor is the edition saved in Settings since Seed started, which it
	// runs on after a restart.
	RestartFor string `json:"restartFor,omitempty"`
}

// handleLicenseStatus exposes the local license state to the UI. The
// unlicensed (Free) state is a valid result, not an error condition.
// Reads the license manager through s.licenseManager() — the single
// Server accessor that D1 will repoint off the service container.
func (s *Server) handleLicenseStatus(w http.ResponseWriter, r *http.Request) {
	resp := LicenseStatusResponse{
		Tier:          license.TierFree.String(),
		TierValue:     int(license.TierFree),
		CanMintTokens: false,
		// Never nil: the UI reads this as string[], and a JSON null would
		// have to be special-cased at every gate.
		Features:   []string{},
		RestartFor: s.licenseSaved.edition(),
	}

	mgr := s.licenseManager()
	if s.licenseStart.lowerThan > license.EffectiveTier(mgr) {
		resp.PreviousTier = s.licenseStart.lowerThan.String()
	}
	if hold := s.licenseHistory.Current(); hold.Edition > license.EffectiveTier(mgr) {
		resp.HistoryTier, resp.HistoryUntil = hold.Edition.String(), hold.Until
	}

	resp.TrialAvailable = s.trialAvailable()
	// A paid license is in force by the same reading of the clock as its term.
	term, inForce := fnd.Term{State: fnd.TermNone}, false
	if mgr != nil {
		term = mgr.Term()
		inForce = term.State != fnd.TermExpired && (term.State != fnd.TermNone || mgr.IsActivated())
	}
	switch term.State {
	case fnd.TermEnding, fnd.TermLastDays:
		resp.DaysLeft = term.DaysRemaining
	case fnd.TermExpired:
		resp.ExpiresAt, resp.ExpiredTier = term.ExpiresAt, expiredTier(mgr).String()
	case fnd.TermNone, fnd.TermActive:
	}

	// GetState still returns an expired, foreign-device or unverified state.
	// It grants nothing, so it reports as Free with the reason it is not in
	// force; only the live grant reaches the fields below.
	if !inForce {
		if problem := s.licenseStart.currentProblem(mgr); problem != nil {
			resp.Reason = problem.Reason
			if s.callerIsAdmin(r) {
				resp.Fix = problem.HostStep()
			}
		}
		apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, resp)
		return
	}

	st := mgr.GetState()
	resp.Activated = true
	if st.Features != nil {
		resp.Features = st.Features
	}
	resp.IsTrialMode = st.IsTrialMode
	resp.ExpiresAt = st.ExpiresAt
	resp.TierValue = st.Tier
	// Route the UI signal through the same catalog lookup the backend gate
	// (tokens.LicenseGate) uses.
	resp.CanMintTokens = mgr.HasFeature("rest_api")
	if st.IsTrialMode {
		resp.Tier = trialEdition
		resp.TrialDaysLeft = mgr.TrialDaysRemaining()
	} else {
		resp.Tier = license.Tier(st.Tier).String()
	}
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, resp)
}

// handleAPITokens routes /api/v1/tokens (POST = mint, GET = list).
func (s *Server) handleAPITokens(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		s.handleAPITokenMint(w, r)
	case http.MethodGet:
		s.handleAPITokenList(w, r)
	default:
		writeMethodNotAllowed(w, r)
	}
}

// mintRequestRefusal normalises req and refuses a name or scope the token may
// not have. #1255: the optional per-token scope must be a legal role and must
// not exceed the minter's own role, or a PAT would defeat the role gate.
// Scope validation stays in the handler (authorization edge concern, ADR-0024).
func (s *Server) errMintingNeedsPro(r *http.Request) *apierr.Error {
	return apierr.New(apierr.Precondition, "API token minting requires the Pro tier.",
		s.upgradeHint(r, license.TierPro))
}

func (s *Server) mintRequestRefusal(r *http.Request, req *MintTokenRequest) *apierr.Error {
	req.Name = strings.TrimSpace(req.Name)
	switch {
	case req.Name == "":
		return apierr.Invalid("name", "`name` is required",
			"Give the token a short label, such as `ci-pipeline`, and resend.")
	case len(req.Name) > tokens.NameMaxLen:
		return apierr.Invalid("name", "`name` must be 64 characters or fewer",
			"Shorten the label to 64 characters or fewer and resend.")
	}
	req.Scope = strings.TrimSpace(req.Scope)
	if req.Scope == "" {
		req.Scope = roles.Viewer
	}
	if !roles.IsValid(req.Scope) {
		return apierr.Invalid("scope", "`scope` must be one of viewer, operator, admin",
			"Use `viewer`, `operator` or `admin`, or omit `scope` for a read-only token.")
	}
	if ownerRole, ok := s.callerRole(r); !ok || roles.Rank(req.Scope) > roles.Rank(ownerRole) {
		return apierr.New(apierr.PermissionDenied, "`scope` may not exceed your own role",
			"Choose a scope at or below your own role, or ask an admin to mint a token with the wider scope.").
			WithField("scope")
	}
	return nil
}

func (s *Server) handleAPITokenMint(w http.ResponseWriter, r *http.Request) {
	username := usernameFromContext(r)
	if username == "" {
		writeErr(
			w,
			r,
			apierr.New(
				apierr.Unauthenticated,
				"Authentication required",
				i18n.FromRequest(r).T("errors.auth.unauthorizedHint"),
			),
		)
		return
	}

	var req MintTokenRequest
	if !decodeJSONStrict(w, r, &req, MaxBodySizeJSON) {
		return
	}
	if refusal := s.mintRequestRefusal(r, &req); refusal != nil {
		writeErr(w, r, refusal)
		return
	}
	// Refuse an unlicensed mint before redeeming the single-use step-up token.
	if !s.identityTokens.MintingAllowed() {
		writeErr(w, r, s.errMintingNeedsPro(r))
		return
	}
	// A token is access that outlives the session, at any scope (D-SEED-167).
	if !s.redeemStepUp(w, r) {
		return
	}

	rec, plaintext, mintErr := tokens.New(username, req.Name, req.Scope)
	if mintErr != nil {
		writeErr(w, r, internalErrMsg(r, mintErr, "The token could not be generated."))
		return
	}

	if insertErr := s.identityTokens.Mint(r.Context(), rec); insertErr != nil {
		switch {
		case s.refuseEndedSession(w, r, insertErr):
		case errors.Is(insertErr, tokens.ErrMintingNotAllowed):
			writeErr(w, r, s.errMintingNeedsPro(r))
		case errors.Is(insertErr, tokens.ErrUnavailable):
			writeErr(
				w,
				r,
				apierr.New(
					apierr.Unavailable,
					"API token storage is not available",
					i18n.FromRequest(r).T("errors.service.notAvailableHint"),
				),
			)
		default:
			writeErr(w, r, internalErrMsg(r, insertErr, "The token could not be saved."))
		}
		return
	}

	s.recordAudit(r, AuditPATCreated, AuditResourceToken, rec.ID, nil, NewTokenListItem(rec))

	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusCreated, MintTokenResponse{
		ID:        rec.ID,
		Name:      rec.Name,
		Token:     plaintext,
		Prefix:    rec.Prefix,
		CreatedAt: rec.CreatedAt,
		Scope:     rec.Scope,
	})
}

func (s *Server) handleAPITokenList(w http.ResponseWriter, r *http.Request) {
	username := usernameFromContext(r)
	if username == "" {
		writeErr(
			w,
			r,
			apierr.New(
				apierr.Unauthenticated,
				"Authentication required",
				i18n.FromRequest(r).T("errors.auth.unauthorizedHint"),
			),
		)
		return
	}

	rows, err := s.identityTokens.List(r.Context(), username)
	if err != nil {
		writeErr(w, r, internalErrMsg(r, err, "Your API tokens could not be listed."))
		return
	}
	out := make([]TokenListItem, 0, len(rows))
	for _, t := range rows {
		out = append(out, NewTokenListItem(t))
	}
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, out)
}

// NewTokenListItem is t as the token list serves it and the audit log records
// it: without the hash.
func NewTokenListItem(t tokens.Record) TokenListItem {
	return TokenListItem{
		ID:         t.ID,
		Name:       t.Name,
		Prefix:     t.Prefix,
		CreatedAt:  t.CreatedAt,
		LastUsedAt: t.LastUsedAt,
		RevokedAt:  t.RevokedAt,
		Scope:      t.Scope,
	}
}

// tokenAudit is the owner's token id as the token list serves it, or nil when
// it cannot be read.
func (s *Server) tokenAudit(ctx context.Context, owner, id string) any {
	rows, err := s.identityTokens.List(ctx, owner)
	if err != nil {
		return nil
	}
	i := slices.IndexFunc(rows, func(t tokens.Record) bool { return t.ID == id })
	if i < 0 {
		return nil
	}
	return NewTokenListItem(rows[i])
}

// tokensInForce is owner's active tokens as the token list serves them, read
// before a password write revokes them, for the audit log.
func (s *Server) tokensInForce(ctx context.Context, owner string) []TokenListItem {
	rows, err := s.identityTokens.List(ctx, owner)
	if err != nil {
		logging.FromContext(ctx).WarnContext(ctx, "API tokens could not be read for the audit log",
			"username", owner, "error", err)
		return nil
	}
	items := make([]TokenListItem, 0, len(rows))
	for _, row := range rows {
		if row.RevokedAt.IsZero() {
			items = append(items, NewTokenListItem(row))
		}
	}
	return items
}

// recordTokensRevoked audits the tokens a password write revoked, one record
// each, as revoking them one by one does.
func (s *Server) recordTokensRevoked(r *http.Request, revoked []TokenListItem) {
	for _, token := range revoked {
		s.recordAudit(r, AuditPATRevoked, AuditResourceToken, token.ID, token, nil)
	}
}

func (s *Server) handleAPITokenRevoke(w http.ResponseWriter, r *http.Request) {
	username := usernameFromContext(r)
	if username == "" {
		writeErr(
			w,
			r,
			apierr.New(
				apierr.Unauthenticated,
				"Authentication required",
				i18n.FromRequest(r).T("errors.auth.unauthorizedHint"),
			),
		)
		return
	}

	id := r.PathValue("tokenId")
	before := s.tokenAudit(r.Context(), username, id)
	if err := s.identityTokens.Revoke(r.Context(), id, username); err != nil {
		switch {
		case s.refuseEndedSession(w, r, err):
		case errors.Is(err, tokens.ErrUnavailable):
			writeErr(
				w,
				r,
				apierr.New(
					apierr.Unavailable,
					"API token storage is not available",
					i18n.FromRequest(r).T("errors.service.notAvailableHint"),
				),
			)
		case errors.Is(err, sql.ErrNoRows):
			writeErr(w, r, apierr.New(
				apierr.NotFound,
				"Token not found or already revoked",
				"List your tokens to see which are still active; a revoked token cannot be used again, so mint a new one if you need it.",
			))
		default:
			writeErr(w, r, internalErrMsg(r, err, "The token could not be revoked."))
		}
		return
	}
	s.recordAudit(r, AuditPATRevoked, AuditResourceToken, id, before, s.tokenAudit(r.Context(), username, id))
	w.WriteHeader(http.StatusNoContent)
}

// tokenResolver answers which active token has a hash.
type tokenResolver func(ctx context.Context, hash string) (tokens.Record, bool)

// clientResolver answers which client owns a user. It is a function rather
// than an interface because the server's database handle is created after the
// middleware chain is built, and a nil pointer boxed in an interface is
// a non-nil interface that panics on call.
type clientResolver func(ctx context.Context, username string) (string, error)

// apiTokenMiddleware sits in front of the existing JWT auth middleware.
// If the request carries `Authorization: Bearer sd_pat_...`, it looks
// up the token, stamps the owner on the request context, and forwards to
// `next` so downstream handlers see an authenticated user. Otherwise it falls through to
// `next` unchanged, letting the JWT middleware handle the request.
func apiTokenMiddleware(
	resolveToken tokenResolver, resolveClient clientResolver, proxies ratelimit.TrustedProxies, next http.Handler,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Only attempt token auth for API paths; static assets and
		// auth endpoints are handled by the existing JWT bypass.
		if !strings.HasPrefix(r.URL.Path, APIVersionPrefix) {
			next.ServeHTTP(w, r)
			return
		}
		authz := r.Header.Get("Authorization")
		if authz == "" {
			next.ServeHTTP(w, r)
			return
		}
		const bearer = "Bearer "
		if !strings.HasPrefix(authz, bearer) {
			next.ServeHTTP(w, r)
			return
		}
		token := strings.TrimPrefix(authz, bearer)
		if !strings.HasPrefix(token, tokens.Prefix) {
			// Not a PAT — let the JWT middleware handle it.
			next.ServeHTTP(w, r)
			return
		}
		rec, ok := resolveToken(r.Context(), tokens.Hash(token))
		if !ok {
			writeErr(w, r, apierr.New(apierr.Unauthenticated, "Invalid or revoked API token", patRejectedHint))
			return
		}
		// Reads ask for no role, so a token without one is refused here and not
		// only where one is needed.
		if !roles.IsValid(rec.Scope) {
			authlog.Forbidden(r.Context(),
				logging.FromContext(r.Context()).With("cause", "token scope is not known"),
				r, authlog.ReasonScope, proxies.ClientIP(r), rec.OwnerUsername)
			writeErr(w, r, apierr.New(apierr.Unauthenticated, "Invalid or revoked API token", patRejectedHint))
			return
		}
		// A PAT's tenancy is its owner's, resolved now rather than stored on
		// the token: one source of truth, and moving a user between clients
		// cannot leave their automation pointed at the old one.
		clientID, clientErr := resolveClient(r.Context(), rec.OwnerUsername)
		if clientErr != nil {
			authlog.Forbidden(r.Context(),
				logging.FromContext(r.Context()).With("cause", "token owner has no client", "error", clientErr),
				r, authlog.ReasonCredentials, proxies.ClientIP(r), rec.OwnerUsername)
			writeErr(w, r, apierr.New(apierr.Unauthenticated, "Invalid or revoked API token", patRejectedHint))
			return
		}
		ctx := logging.WithUserID(r.Context(), rec.OwnerUsername)
		ctx = auth.WithClientID(ctx, clientID)
		// #2450: tell the JWT and CSRF middlewares downstream that this
		// request is already authenticated. Without it the JWT middleware
		// validates the `sd_pat_…` bearer as a JWT and rejects it.
		ctx = auth.WithAPITokenAuth(ctx)
		ctx = auth.WithUsername(ctx, rec.OwnerUsername)
		// #1255: thread the per-token scope so callerRole can clamp the
		// effective role at min(owner.role, token.scope). #2632: on the
		// context, not a header — the same reason the username moved.
		ctx = auth.WithTokenScope(ctx, rec.Scope)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// resolveClientID answers which client owns a user, for the PAT seam.
func (s *Server) resolveClientID(ctx context.Context, username string) (string, error) {
	return app.ResolveClientID(ctx, s.persist, username)
}
