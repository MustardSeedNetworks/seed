// SPDX-License-Identifier: BUSL-1.1

package api

// An account single sign-on created is admitted by its identity provider at
// every sign-in. A passkey or authenticator app kept here would go on working
// after the provider cut the person off, so such an account has neither: the
// enrolment routes refuse it, and one enrolled before this rule is removed at
// the account's next sign-in. A local account linked to a provider has its own
// password and keeps both.

import (
	"errors"
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/authlog"

	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// requireOwnSignIn guards a route that enrols a second factor. It wraps
// requireStepUp, so an account that cannot have one is told so before it is
// asked to confirm anything.
func (s *Server) requireOwnSignIn(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.identityMFA.Available() {
			next(w, r) // nothing can be enrolled; the route says so itself
			return
		}
		switch _, err := s.ssoAccount(r.Context(), usernameFromContext(r)); {
		case errors.Is(err, errPasswordAccount):
			next(w, r)
		case err == nil:
			writeErr(w, r, localErr(r, apierr.Conflict,
				"errors.mfa.managedByProvider", "errors.mfa.managedByProviderHint"))
		default:
			writeErr(w, r, internalErr(r, err, "errors.mfa.setupFailed"))
		}
	}
}

// refusePasskeyOfSSOAccount ends a passkey sign-in or password reset by an
// account single sign-on created: it removes the account's factors and refuses
// the request. It reports whether it answered.
func (s *Server) refusePasskeyOfSSOAccount(w http.ResponseWriter, r *http.Request, username string) bool {
	account, err := s.ssoAccount(r.Context(), username)
	if errors.Is(err, errPasswordAccount) {
		return false
	}
	if err == nil {
		err = s.removeFactors(r, account)
	}
	if err != nil {
		writeErr(w, r, internalErr(r, err, "errors.mfa.passkeySignInFailed"))
		return true
	}
	authlog.Forbidden(r.Context(), logging.FromContext(r.Context()).With("factor", "webauthn"), r,
		authlog.ReasonCredentials, s.proxies.ClientIP(r), username)
	writeErr(w, r, localErr(r, apierr.PermissionDenied, "errors.mfa.useSignOn", "errors.mfa.useSignOnHint"))
	return true
}

// removeFactors removes every second factor account has, which also ends its
// sessions, and logs each kind removed. An account with none is left alone.
func (s *Server) removeFactors(r *http.Request, account *users.User) error {
	ctx := r.Context()
	if !s.identityMFA.Available() {
		return nil
	}
	_, totpEnabled, err := s.identityMFA.GetTOTP(ctx, account.Username)
	if err != nil {
		return err
	}
	passkeys, err := s.identityMFA.ListWebAuthnCredentials(ctx, account.ID)
	if err != nil {
		return err
	}
	if !totpEnabled && len(passkeys) == 0 {
		return nil
	}
	removed, err := s.identityMFA.ResetFactors(ctx, account.Username)
	if err != nil {
		return err
	}
	// A recovery grant one of the removed passkeys earned must not outlive it.
	s.passkeyGrants.Clear()
	logger := logging.FromContext(ctx).With("source", "sso_managed")
	clientIP := s.proxies.ClientIP(r)
	if removed.TOTP {
		authlog.FactorChanged(
			ctx,
			logger,
			r,
			authlog.EventFactorRemoved,
			authlog.FactorTOTP,
			clientIP,
			account.Username,
		)
	}
	if removed.Passkeys > 0 {
		authlog.FactorChanged(
			ctx,
			logger,
			r,
			authlog.EventFactorRemoved,
			authlog.FactorPasskey,
			clientIP,
			account.Username,
		)
	}
	return nil
}
