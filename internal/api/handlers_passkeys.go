package api

// The signed-in user's passkeys, as the account page manages them: list,
// rename and remove by the credential's ID, base64url without padding (the
// same ID roots credstore gives a passkey). Every route is scoped to the
// caller's own account, so another account's ID is not found. Removal changes
// how the account signs in, so its route is step-up gated; a rename changes
// only a label. Enrolment is in handlers_webauthn.go.

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/authlog"
	"github.com/MustardSeedNetworks/roots/pkg/credstore"

	"github.com/MustardSeedNetworks/seed/internal/identity/mfa"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// WebAuthnRegisterFinishRequest is the POST /api/v1/auth/webauthn/register/finish
// body: the browser's attestation and the name the user gave the passkey.
type WebAuthnRegisterFinishRequest struct {
	Name       string          `json:"name"`
	Credential json.RawMessage `json:"credential"`
}

// PasskeyEntry is one passkey on the account page.
type PasskeyEntry struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
}

// PasskeyRenameRequest is the POST /api/v1/auth/webauthn/credentials/{id}/rename body.
type PasskeyRenameRequest struct {
	Name string `json:"name"`
}

// validPasskeyName is roots credstore's rule for a passkey name, so a name
// reads the same in every product: non-empty, no surrounding space, valid
// UTF-8, at most credstore.MaxPasskeyNameRunes characters.
func validPasskeyName(name string) bool {
	return name != "" && strings.TrimSpace(name) == name && utf8.ValidString(name) &&
		utf8.RuneCountInString(name) <= credstore.MaxPasskeyNameRunes
}

func errPasskeyName(r *http.Request) error {
	return localErr(r, apierr.InvalidInput, "errors.mfa.passkeyName", "errors.mfa.passkeyNameHint").WithField("name")
}

// passkeyOwner is the signed-in caller's account, which every passkey route
// acts on.
func (s *Server) passkeyOwner(w http.ResponseWriter, r *http.Request) (*users.User, bool) {
	username := usernameFromContext(r)
	if username == "" || !s.identityMFA.Available() {
		writeErr(w, r, localErr(r, apierr.Unauthenticated, "errors.auth.unauthorized", "errors.auth.unauthorizedHint"))
		return nil, false
	}
	user, err := s.identityUsers.Get(r.Context(), username)
	if err != nil {
		writeErr(w, r, internalErr(r, err, "errors.mfa.passkeyLoadFailed"))
		return nil, false
	}
	return user, true
}

// writePasskeyChangeErr answers a rename or remove the store refused.
func writePasskeyChangeErr(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, mfa.ErrCredentialNotFound) {
		writeErr(w, r, localErr(r, apierr.NotFound, "errors.mfa.passkeyNotFound", "errors.mfa.passkeyNotFoundHint"))
		return
	}
	writeErr(w, r, internalErr(r, err, "errors.mfa.passkeyChangeFailed"))
}

// passkeyID decodes the {id} path value. One that is not base64url names no
// passkey, so it is answered as not found.
func passkeyID(r *http.Request) ([]byte, error) {
	id, err := base64.RawURLEncoding.DecodeString(r.PathValue("id"))
	if err != nil || len(id) == 0 {
		return nil, mfa.ErrCredentialNotFound
	}
	return id, nil
}

// handlePasskeyList lists the caller's passkeys, oldest first.
func (s *Server) handlePasskeyList(w http.ResponseWriter, r *http.Request) {
	user, ok := s.passkeyOwner(w, r)
	if !ok {
		return
	}
	stored, err := s.identityMFA.ListWebAuthnCredentials(r.Context(), user.ID)
	if err != nil {
		writeErr(w, r, internalErr(r, err, "errors.mfa.passkeyLoadFailed"))
		return
	}
	entries := make([]PasskeyEntry, len(stored))
	for i, c := range stored {
		entries[i] = PasskeyEntry{
			ID:         base64.RawURLEncoding.EncodeToString(c.CredentialID),
			Name:       c.Name,
			CreatedAt:  c.CreatedAt,
			LastUsedAt: c.LastUsedAt,
		}
	}
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, entries)
}

// handlePasskeyRename relabels one of the caller's passkeys.
func (s *Server) handlePasskeyRename(w http.ResponseWriter, r *http.Request) {
	var req PasskeyRenameRequest
	if !decodeJSONStrict(w, r, &req, MaxBodySizeAuth) {
		return
	}
	if !validPasskeyName(req.Name) {
		writeErr(w, r, errPasskeyName(r))
		return
	}
	user, ok := s.passkeyOwner(w, r)
	if !ok {
		return
	}
	id, err := passkeyID(r)
	if err == nil {
		err = s.identityMFA.RenameWebAuthnCredential(r.Context(), user.ID, id, req.Name)
	}
	if s.refuseEndedSession(w, r, err) {
		return
	}
	if err != nil {
		writePasskeyChangeErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handlePasskeyRemove removes one of the caller's passkeys; requireStepUp has
// confirmed the password. Removing the last one is allowed: the password
// stays a way in.
func (s *Server) handlePasskeyRemove(w http.ResponseWriter, r *http.Request) {
	user, ok := s.passkeyOwner(w, r)
	if !ok {
		return
	}
	before := s.mfaStatus(r.Context(), user.Username)
	id, err := passkeyID(r)
	if err == nil {
		err = s.identityMFA.DeleteWebAuthnCredential(r.Context(), user.ID, id)
	}
	if s.refuseEndedSession(w, r, err) {
		return
	}
	if err != nil {
		writePasskeyChangeErr(w, r, err)
		return
	}
	recordMFAAuditEvent(r, user.Username, "webauthn", mfaStatusDisabled)
	authlog.FactorChanged(r.Context(), logging.FromContext(r.Context()), r, authlog.EventFactorRemoved,
		authlog.FactorPasskey, s.proxies.ClientIP(r), user.Username)
	s.recordAudit(r, auditMFAUpdated, auditResourceUser, user.Username, before, s.mfaStatus(r.Context(), user.Username))
	w.WriteHeader(http.StatusNoContent)
}
