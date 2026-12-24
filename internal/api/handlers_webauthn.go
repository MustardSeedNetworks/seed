package api

// handlers_webauthn.go holds the passkey endpoints: enrolment for a signed-in
// user and passwordless sign-in. roots/pkg/passkey owns the ceremonies and
// the fleet's verification policy (discoverable credentials, user
// verification, single-use browser-bound challenges); this file owns seed's
// routes, the cookie that binds a ceremony to its browser, and storage. The
// TOTP endpoints and the shared MFA helpers are in handlers_mfa.go.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/authlog"

	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/MustardSeedNetworks/roots/pkg/passkey"
	"github.com/MustardSeedNetworks/roots/pkg/stepup"

	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/identity/mfa"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// userHandleFromID encodes a SQLite AUTOINCREMENT row ID as the
// fixed-size byte slice required by the WebAuthn user handle. We emit
// the int64's natural two's-complement big-endian representation so
// the encoding round-trips any value; rowIDs in seed are always
// positive, but the bit-exact form keeps the encoding future-proof.
func userHandleFromID(rowID int64) []byte {
	const (
		handleSize = 8
		bitsPerB   = 8
		byteMask   = 0xFF
	)
	id := make([]byte, handleSize)
	for i := range handleSize {
		// Shift out one byte at a time; arithmetic right-shift on
		// int64 is well-defined and the byte() cast keeps the low 8
		// bits — no gosec G115 because both ends of the conversion
		// are explicitly masked to byte-sized values.
		shift := (handleSize - 1 - i) * bitsPerB
		id[i] = byte((rowID >> shift) & byteMask)
	}
	return id
}

// passkeyCeremonyTTL matches roots' ceremony timeout: the cookie lives
// no longer than the challenge it names.
const passkeyCeremonyTTL = 5 * time.Minute

// passkeyCookieScope returns a ceremony cookie's name and path. Each purpose
// has its own cookie scoped to its own finish route, so it travels with no
// other request.
func passkeyCookieScope(purpose passkey.Purpose) (string, string) {
	switch purpose {
	case passkey.Registration:
		return "seed_passkey_register", APIVersionPrefix + "/auth/webauthn/register/finish"
	case passkey.Recovery:
		return "seed_passkey_recovery", APIVersionPrefix + "/recovery/passkey/finish"
	case passkey.Login:
	}
	return "seed_passkey_login", APIVersionPrefix + "/auth/webauthn/login/finish"
}

func setPasskeyCookie(w http.ResponseWriter, purpose passkey.Purpose, value string, maxAge int) {
	name, path := passkeyCookieScope(purpose)
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     path,
		MaxAge:   maxAge,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
}

// startPasskeyCeremony keeps the session server-side under a random browser
// secret and hands the browser only "<ceremony id>.<secret>" in an HttpOnly
// cookie. account is the user handle for enrolment and empty for sign-in.
func (s *Server) startPasskeyCeremony(
	w http.ResponseWriter, purpose passkey.Purpose, session *passkey.Session, account string,
) error {
	const secretBytes = 32
	secret := make([]byte, secretBytes)
	_, _ = rand.Read(secret) // crypto/rand.Read never returns an error
	browser := base64.RawURLEncoding.EncodeToString(secret)
	id, err := s.passkeyCeremonies.Add(*session, passkey.Binding{
		Browser: browser, AccountID: account, Purpose: purpose,
	})
	if err != nil {
		return err
	}
	setPasskeyCookie(w, purpose, id+"."+browser, int(passkeyCeremonyTTL.Seconds()))
	return nil
}

// takePasskeyCeremony consumes the ceremony the request's cookie names. The
// cookie is spent either way: a failed finish needs a fresh challenge.
func (s *Server) takePasskeyCeremony(
	w http.ResponseWriter, r *http.Request, purpose passkey.Purpose, account string,
) (passkey.Session, bool) {
	setPasskeyCookie(w, purpose, "", -1)
	name, _ := passkeyCookieScope(purpose)
	cookie, err := r.Cookie(name)
	if err != nil {
		return passkey.Session{}, false
	}
	id, browser, ok := strings.Cut(cookie.Value, ".")
	if !ok {
		return passkey.Session{}, false
	}
	return s.passkeyCeremonies.Take(id, passkey.Binding{
		Browser: browser, AccountID: account, Purpose: purpose,
	})
}

// passkeyUser is a seed account as go-webauthn sees it: the row-ID user
// handle, the username, and the complete stored credentials.
type passkeyUser struct {
	handle      []byte
	name        string
	credentials []webauthn.Credential
}

func (u *passkeyUser) WebAuthnID() []byte                         { return u.handle }
func (u *passkeyUser) WebAuthnName() string                       { return u.name }
func (u *passkeyUser) WebAuthnDisplayName() string                { return u.name }
func (u *passkeyUser) WebAuthnCredentials() []webauthn.Credential { return u.credentials }

// loadPasskeyUser builds the account's ceremony view through the users
// use-case and the MFA store.
func (s *Server) loadPasskeyUser(ctx context.Context, username string) (*passkeyUser, *users.User, error) {
	if !s.identityMFA.Available() {
		return nil, nil, errors.New("database not available")
	}
	user, err := s.identityUsers.Get(ctx, username)
	if err != nil {
		return nil, nil, err
	}
	if !user.IsActive {
		return nil, nil, users.ErrUserInactive
	}
	stored, err := s.identityMFA.ListWebAuthnCredentials(ctx, user.ID)
	if err != nil {
		return nil, nil, err
	}
	credentials := make([]webauthn.Credential, 0, len(stored))
	for _, c := range stored {
		credential, decodeErr := passkey.UnmarshalCredential(c.Record)
		if decodeErr != nil {
			return nil, nil, decodeErr
		}
		credentials = append(credentials, credential)
	}
	return &passkeyUser{
		handle: userHandleFromID(user.ID), name: user.Username, credentials: credentials,
	}, user, nil
}

// handleWebAuthnRegisterBegin starts the registration ceremony for the
// authenticated user. Returns the credential creation options the
// browser should pass to navigator.credentials.create().
func (s *Server) handleWebAuthnRegisterBegin(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	if !requirePost(w, r) {
		return
	}
	username := usernameFromContext(r)
	if username == "" || s.passkeys == nil {
		writeErr(w, r, localErr(r, apierr.Unauthenticated, "errors.auth.unauthorized", "errors.auth.unauthorizedHint"))
		return
	}
	user, _, err := s.loadPasskeyUser(r.Context(), username)
	if err != nil {
		writeErr(w, r, internalErr(r, err, "errors.mfa.passkeyLoadFailed"))
		return
	}
	opts, session, err := s.passkeys.BeginRegistration(user)
	if err == nil {
		err = s.startPasskeyCeremony(w, passkey.Registration, session, string(user.handle))
	}
	if err != nil {
		writeErr(w, r, internalErr(r, err, "errors.mfa.passkeyBeginFailed"))
		return
	}
	logger.InfoContext(r.Context(), "WebAuthn registration started",
		"event", "webauthn_register", "username", username, "result", "begin")
	apierr.WriteJSON(w, r, logger, http.StatusOK, newWebAuthnCreationOptions(opts, user.handle))
}

// handleWebAuthnRegisterFinish completes the registration ceremony and
// persists the new credential, under the name the user gave it, to
// webauthn_credentials.
func (s *Server) handleWebAuthnRegisterFinish(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	if !requirePost(w, r) {
		return
	}
	claims, err := stepUpClaims(r)
	if err != nil {
		s.refuseStepUp(w, r, stepup.ErrBrowserOnly)
		return
	}
	username := claims.Username
	if s.passkeys == nil {
		writeErr(w, r, localErr(r, apierr.Unauthenticated, "errors.auth.unauthorized", "errors.auth.unauthorizedHint"))
		return
	}
	// A refused name leaves the ceremony in place, so the same credential can
	// be saved again under a name that passes.
	var req WebAuthnRegisterFinishRequest
	if !decodeJSONStrict(w, r, &req, MaxBodySizePasskey) {
		return
	}
	if !validPasskeyName(req.Name) {
		writeErr(w, r, errPasskeyName(r))
		return
	}
	user, dbUser, err := s.loadPasskeyUser(r.Context(), username)
	if err != nil {
		writeErr(w, r, internalErr(r, err, "errors.mfa.passkeyLoadFailed"))
		return
	}
	session, ok := s.takePasskeyCeremony(w, r, passkey.Registration, string(user.handle))
	if !ok {
		writeErr(w, r, localErr(r, apierr.InvalidInput, "errors.mfa.sessionExpired", "errors.mfa.sessionExpiredHint"))
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(req.Credential))
	credential, err := s.passkeys.FinishRegistration(user, session, r)
	if err != nil {
		logger.WarnContext(r.Context(), "WebAuthn finish registration failed", "error", err,
			"event", "webauthn_register", "username", username, "result", "rejected")
		writeErr(
			w,
			r,
			localErr(r, apierr.InvalidInput, "errors.mfa.registrationFailed", "errors.mfa.registrationFailedHint"),
		)
		return
	}
	before := s.mfaStatus(r.Context(), username)
	record, err := passkey.MarshalCredential(*credential)
	if err == nil {
		_, err = s.identityMFA.AddWebAuthnCredential(r.Context(), dbUser.ID, mfa.WebAuthnCredential{
			CredentialID: credential.ID, Name: req.Name, Record: record,
		})
	}
	if s.refuseEndedSession(w, r, err) {
		return
	}
	if err != nil {
		writeErr(w, r, internalErr(r, err, "errors.mfa.passkeySaveFailed"))
		return
	}
	authlog.FactorChanged(r.Context(), logger, r, authlog.EventFactorEnrolled, authlog.FactorPasskey,
		s.proxies.ClientIP(r), username)
	s.recordAudit(r, auditMFAUpdated, auditResourceUser, username, before, s.mfaStatus(r.Context(), username))
	apierr.WriteJSON(w, r, logger, http.StatusOK, MFAToggleResponse{
		Status:  "registered",
		Enabled: true,
	})
}

// ----------------------------------------------------------------------
// WebAuthn login
// ----------------------------------------------------------------------

// resolvePasskeyOwner maps a discoverable assertion to the active account
// holding the credential, and stores its username in owner once the user
// handle matches.
func (s *Server) resolvePasskeyOwner(ctx context.Context, owner *string) webauthn.DiscoverableUserHandler {
	return func(credentialID, userHandle []byte) (webauthn.User, error) {
		username, err := s.identityMFA.WebAuthnCredentialOwner(ctx, credentialID)
		if err != nil {
			return nil, err
		}
		user, _, err := s.loadPasskeyUser(ctx, username)
		if err != nil {
			return nil, err
		}
		if string(user.handle) != string(userHandle) {
			return nil, mfa.ErrCredentialNotFound
		}
		*owner = username
		return user, nil
	}
}

// handleWebAuthnLoginBegin starts a username-free sign-in: the browser offers
// whichever discoverable passkey it holds for this relying party.
func (s *Server) handleWebAuthnLoginBegin(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)
	if !requirePost(w, r) {
		return
	}
	if s.handleLoginRateLimited(w, r, logger, localizer, s.proxies.ClientIP(r)) {
		return
	}
	if s.passkeys == nil {
		writeErr(
			w,
			r,
			localErr(r, apierr.Unavailable, "errors.mfa.passkeyUnavailable", "errors.mfa.passkeyUnavailableHint"),
		)
		return
	}
	opts, session, err := s.passkeys.BeginLogin()
	if err == nil {
		err = s.startPasskeyCeremony(w, passkey.Login, session, "")
	}
	if err != nil {
		// The ceremony store is bounded; a full one is a transient refusal.
		logger.WarnContext(r.Context(), "WebAuthn begin login failed", "error", err)
		writeErr(w, r, localErr(r, apierr.Unavailable, "errors.mfa.passkeyBusy", "errors.mfa.passkeyBusyHint"))
		return
	}
	apierr.WriteJSON(w, r, logger, http.StatusOK, newWebAuthnRequestOptions(opts))
}

// handleWebAuthnLoginFinish verifies the assertion, persists the updated
// credential record, and issues a session.
func (s *Server) handleWebAuthnLoginFinish(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)
	if !requirePost(w, r) {
		return
	}
	clientIP := s.proxies.ClientIP(r)
	if s.handleLoginRateLimited(w, r, logger, localizer, clientIP) {
		return
	}
	if s.passkeys == nil {
		writeErr(
			w,
			r,
			localErr(r, apierr.Unavailable, "errors.mfa.passkeyUnavailable", "errors.mfa.passkeyUnavailableHint"),
		)
		return
	}
	session, ok := s.takePasskeyCeremony(w, r, passkey.Login, "")
	if !ok {
		writeErr(w, r, localErr(r, apierr.InvalidInput, "errors.mfa.sessionExpired", "errors.mfa.sessionExpiredHint"))
		return
	}

	var username string
	_, credential, err := s.passkeys.FinishLogin(s.resolvePasskeyOwner(r.Context(), &username), session, r)
	if err != nil {
		recordMFAAuditEvent(r, username, "webauthn", "rejected")
		s.loginRateLimiter().Allow(clientIP)
		writeErr(
			w,
			r,
			localErr(r, apierr.Unauthenticated, "errors.mfa.assertionFailed", "errors.mfa.assertionFailedHint"),
		)
		return
	}

	if s.refusePasskeyOfSSOAccount(w, r, username) {
		return
	}
	s.completeWebAuthnLogin(w, r, username, credential)
}

func (s *Server) completeWebAuthnLogin(
	w http.ResponseWriter, r *http.Request, username string, credential *webauthn.Credential,
) {
	logger := logging.FromContext(r.Context())
	record, err := passkey.MarshalCredential(*credential)
	if err == nil {
		err = s.identityMFA.UpdateWebAuthnCredential(r.Context(), credential.ID, record)
	}
	if err != nil {
		recordMFAAuditEvent(r, username, "webauthn", "rejected")
		writeErr(w, r, internalErr(r, err, "errors.mfa.passkeySignInFailed"))
		return
	}

	recordMFAAuditEvent(r, username, "webauthn", "success")
	clientIP := s.proxies.ClientIP(r)
	s.loginRateLimiter().Reset(clientIP)
	authlog.Succeeded(r.Context(), logger.With("factor", "webauthn"), r, authlog.EventLogin, clientIP, username)

	resp, tokenErr := s.openSession(w, username)
	if tokenErr != nil {
		writeErr(w, r, internalErr(r, tokenErr, "errors.mfa.loginSessionFailed"))
		return
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, resp)
}
