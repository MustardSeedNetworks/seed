package api

// sso_settings.go is the admin surface for single sign-on: the provider list
// with its group-to-role map, and linking an identity to a local account
// (msn-owner-decisions §33). Every write is admin-only and Pro. The client
// secret is write-only: it is stored as keyring ciphertext and the read model
// says only whether one is set.

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/sso"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// maxSSOProviders bounds the provider list a settings write may carry.
const maxSSOProviders = 16

// maxDisplayNameLen matches the config schema's display_name maxLength.
const maxDisplayNameLen = 64

// maxProviderIDLen matches the config schema's id pattern.
const maxProviderIDLen = 32

// validProviderID reports whether id matches the config schema's
// ^[a-z0-9][a-z0-9-]{0,31}$: it appears in sign-in URLs and on user records.
func validProviderID(id string) bool {
	if id == "" || len(id) > maxProviderIDLen || id[0] == '-' {
		return false
	}
	for _, c := range id {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}

// SSORoleMapping grants Role to members of Group.
type SSORoleMapping struct {
	Group string `json:"group"`
	Role  string `json:"role"  jsonschema:"enum=viewer,enum=operator,enum=admin"`
}

// SSOProviderSettings is one provider as the settings page edits it.
type SSOProviderSettings struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	Enabled     bool   `json:"enabled"`
	Issuer      string `json:"issuer"`
	ClientID    string `json:"clientId"`
	// ClientSecret is write-only. Empty keeps the stored secret.
	ClientSecret string `json:"clientSecret,omitempty"`
	// HasClientSecret is read-only: whether a secret is stored.
	HasClientSecret bool `json:"hasClientSecret"`
	// ClientSecretNeedsReentry is read-only: the stored secret cannot be
	// decrypted, so the provider is not on the sign-in page.
	ClientSecretNeedsReentry bool             `json:"clientSecretNeedsReentry"`
	RedirectURL              string           `json:"redirectUrl"`
	Scopes                   []string         `json:"scopes"`
	GroupsClaim              string           `json:"groupsClaim"`
	RoleMap                  []SSORoleMapping `json:"roleMap"`
}

// SSOSettingsResponse is the provider list, without secrets.
type SSOSettingsResponse struct {
	Providers []SSOProviderSettings `json:"providers"`
}

// SSOSettingsRequest replaces the whole provider list.
type SSOSettingsRequest struct {
	Providers []SSOProviderSettings `json:"providers"`
}

// handleSSOSettings serves GET and PUT /api/v1/sso/settings.
func (s *Server) handleSSOSettings(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if r.Method == http.MethodPut {
		s.updateSSOSettings(w, r)
		return
	}
	s.config.RLock()
	out := ssoSettingsResponse(s.config.Auth.SSO.Providers)
	for i, pc := range s.config.Auth.SSO.Providers {
		out.Providers[i].ClientSecretNeedsReentry = s.config.SecretNeedsReentry(pc.ClientSecret)
	}
	s.config.RUnlock()
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, out)
}

// ssoSettingsResponse is the provider list as the API serves it: a client
// secret shows only as hasClientSecret.
func ssoSettingsResponse(providers []config.SSOProviderConfig) SSOSettingsResponse {
	out := SSOSettingsResponse{Providers: make([]SSOProviderSettings, 0, len(providers))}
	for _, pc := range providers {
		out.Providers = append(out.Providers, ssoSettingsFromConfig(pc))
	}
	return out
}

func ssoSettingsFromConfig(pc config.SSOProviderConfig) SSOProviderSettings {
	roleMap := make([]SSORoleMapping, 0, len(pc.RoleMap))
	for _, m := range pc.RoleMap {
		roleMap = append(roleMap, SSORoleMapping{Group: m.Group, Role: m.Role})
	}
	return SSOProviderSettings{
		ID: pc.ID, DisplayName: pc.DisplayName, Enabled: pc.Enabled, Issuer: pc.Issuer,
		ClientID: pc.ClientID, HasClientSecret: pc.ClientSecret != "", RedirectURL: pc.RedirectURL,
		Scopes: append([]string{}, pc.Scopes...), GroupsClaim: pc.GroupsClaim, RoleMap: roleMap,
	}
}

// errSealedInput refuses an encrypted value entered as a secret.
func errSealedInput() *apierr.Error {
	return apierr.New(apierr.InvalidInput, "The value is already encrypted.",
		"Enter the password, community or key itself. Seed encrypts it when it saves.")
}

func (s *Server) updateSSOSettings(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	var req SSOSettingsRequest
	if !decodeJSONStrict(w, r, &req, MaxBodySizeJSON) {
		return
	}
	if err := validateSSOSettings(req.Providers); err != nil {
		writeErr(w, r, err)
		return
	}
	keyring, err := s.config.CredentialKeyring()
	if err != nil {
		writeErr(w, r, internalErrMsg(r, err, "The client secret could not be encrypted."))
		return
	}

	changed := s.watchCredentials()
	s.config.Lock()
	previous := s.config.Auth.SSO.Providers
	stored := make(map[string]config.SSOProviderConfig, len(previous))
	for _, pc := range previous {
		stored[pc.ID] = pc
	}
	next := make([]config.SSOProviderConfig, 0, len(req.Providers))
	for _, p := range req.Providers {
		old, kept := stored[p.ID]
		// A kept secret belongs to the issuer it was issued by; it is never
		// sent to another one.
		if kept && p.ClientSecret == "" && old.ClientSecret != "" && !config.SameURL(old.Issuer, p.Issuer) {
			s.config.Unlock()
			writeErr(
				w,
				r,
				apierr.Invalid("clientSecret", "The issuer changed, so the stored client secret no longer applies.",
					"Enter the client secret the new issuer gave you."),
			)
			return
		}
		secret := old.ClientSecret
		if p.ClientSecret != "" {
			if secret, err = keyring.EncryptValue(p.ClientSecret); err != nil {
				s.config.Unlock()
				if errors.Is(err, config.ErrSealedInput) {
					writeErr(w, r, errSealedInput().WithField("clientSecret"))
					return
				}
				writeErr(w, r, internalErrMsg(r, err, "The client secret could not be encrypted."))
				return
			}
		}
		next = append(next, ssoConfigFromSettings(p, secret))
	}
	s.config.Auth.SSO.Providers = next
	s.config.Unlock()

	if err = s.config.Save(s.configPath); err != nil {
		writeErr(w, r, osErrMsg(r, err, "The single sign-on settings could not be saved to the configuration file"))
		return
	}
	s.initSSOProviders()
	logger.InfoContext(r.Context(), "SSO settings updated", "providers", len(next),
		"username", usernameFromContext(r), "event", "config.sso.updated")
	recordSettingsAudit(s, r, auditSSOUpdated, "sso", ssoSettingsResponse(previous), ssoSettingsResponse(next),
		changed()...)
	s.endChangedAdmissions(r, previous, next)
	apierr.WriteJSON(w, r, logger, http.StatusOK, StatusUpdatedResponse{Status: "updated"})
}

// endChangedAdmissions ends the sessions of the accounts each provider created
// when the save changed who that provider admits: removed, disabled, moved to
// another issuer, or given another groups claim or role map. They sign in again
// under the new rules instead of keeping their sessions for up to a week.
func (s *Server) endChangedAdmissions(r *http.Request, previous, next []config.SSOProviderConfig) {
	after := make(map[string]config.SSOProviderConfig, len(next))
	for _, pc := range next {
		after[pc.ID] = pc
	}
	logger := logging.FromContext(r.Context())
	for _, old := range previous {
		now, ok := after[old.ID]
		if ok && now.Enabled && now.Issuer == old.Issuer && now.GroupsClaim == old.GroupsClaim &&
			slices.Equal(now.RoleMap, old.RoleMap) {
			continue
		}
		ended, err := s.identitySSO.EndSessions(r.Context(), old.Issuer)
		if err != nil {
			logger.ErrorContext(r.Context(), "SSO sessions could not be ended after a settings change",
				"provider", old.ID, "error", err, "event", "auth.sso.sessions_end_failed")
			continue
		}
		logger.InfoContext(r.Context(), "SSO sessions ended after a settings change",
			"provider", old.ID, "accounts", ended, "event", "auth.sso.sessions_ended")
	}
}

func ssoConfigFromSettings(p SSOProviderSettings, secret string) config.SSOProviderConfig {
	roleMap := make([]config.SSORoleMapping, 0, len(p.RoleMap))
	for _, m := range p.RoleMap {
		roleMap = append(roleMap, config.SSORoleMapping{Group: m.Group, Role: m.Role})
	}
	return config.SSOProviderConfig{
		Enabled: p.Enabled, ID: p.ID, DisplayName: p.DisplayName, Issuer: p.Issuer,
		ClientID: p.ClientID, ClientSecret: secret, RedirectURL: p.RedirectURL,
		Scopes: p.Scopes, GroupsClaim: p.GroupsClaim, RoleMap: roleMap,
	}
}

// validateSSOSettings refuses a provider list that could never sign anyone in,
// naming the first field at fault.
func validateSSOSettings(providers []SSOProviderSettings) *apierr.Error {
	if len(providers) > maxSSOProviders {
		return apierr.Invalid("providers", fmt.Sprintf("At most %d providers can be configured.", maxSSOProviders),
			"Remove a provider and save again.")
	}
	seen := make(map[string]bool, len(providers))
	for i, p := range providers {
		field := func(name string) string { return fmt.Sprintf("providers[%d].%s", i, name) }
		switch {
		case !validProviderID(p.ID):
			return apierr.Invalid(field("id"), "The provider ID is not valid.",
				"Use up to 32 lowercase letters, digits and hyphens.")
		case seen[p.ID]:
			return apierr.Invalid(field("id"), "Two providers have the same ID.", "Give each provider its own ID.")
		case len(p.DisplayName) > maxDisplayNameLen:
			return apierr.Invalid(field("displayName"), "The display name is too long.",
				fmt.Sprintf("Use at most %d characters.", maxDisplayNameLen))
		case !isHTTPSURL(p.Issuer):
			return apierr.Invalid(field("issuer"), "The issuer must be an https URL.",
				"Copy the issuer exactly as the identity provider publishes it.")
		case p.ClientID == "":
			return apierr.Invalid(field("clientId"), "The client ID is required.",
				"Copy it from the application registered with the identity provider.")
		case !isHTTPSURL(p.RedirectURL):
			return apierr.Invalid(field("redirectUrl"), "The redirect URL must be an https URL.",
				"Use https://<this host>/api/v1/sso/callback.")
		}
		for j, m := range p.RoleMap {
			if m.Group == "" || !roles.IsValid(m.Role) {
				return apierr.Invalid(field(fmt.Sprintf("roleMap[%d]", j)),
					"Each mapping needs a group and a role of viewer, operator or admin.",
					"Fix or remove the mapping.")
			}
		}
		seen[p.ID] = true
	}
	return nil
}

func isHTTPSURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
}

// SSOIdentityLinkRequest names the identity to link to a local account.
type SSOIdentityLinkRequest struct {
	Issuer  string `json:"issuer"`
	Subject string `json:"subject"`
}

// handleSSOIdentity serves PUT and DELETE /api/v1/users/{username}/sso-identity:
// an administrator links an identity to a local account, or removes it.
func (s *Server) handleSSOIdentity(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	logger := logging.FromContext(r.Context())
	username := r.PathValue("username")
	// Only the audit row needs the account as it was; Link and Unlink answer
	// for one that does not exist.
	before, _ := s.identityUsers.Get(r.Context(), username)
	var err error
	if r.Method == http.MethodDelete {
		err = s.identitySSO.Unlink(r.Context(), username)
	} else {
		var req SSOIdentityLinkRequest
		if !decodeJSONStrict(w, r, &req, MaxBodySizeJSON) {
			return
		}
		if !isHTTPSURL(req.Issuer) {
			writeErr(w, r, apierr.Invalid("issuer", "The issuer must be an https URL.",
				"Use the issuer of a configured provider."))
			return
		}
		err = s.identitySSO.Link(r.Context(), username, req.Issuer, req.Subject)
	}
	switch {
	case err == nil:
	case s.refuseEndedSession(w, r, err):
		return
	case errors.Is(err, users.ErrUserNotFound):
		writeErr(w, r, apierr.New(apierr.NotFound, "No such local account.", "Pick an account from the user list."))
		return
	case errors.Is(err, sso.ErrIdentityTaken):
		writeErr(w, r, apierr.New(apierr.Conflict, "That identity is already linked to another account.",
			"Unlink it from the other account first."))
		return
	case errors.Is(err, sso.ErrNotLocal):
		writeErr(w, r, apierr.New(apierr.Conflict, "Only a local account can be linked.",
			"This account was created by single sign-on and already has its identity."))
		return
	case errors.Is(err, sso.ErrIncomplete):
		writeErr(w, r, apierr.Invalid("subject", "The subject is required.",
			"Use the identity's sub claim from the identity provider."))
		return
	default:
		writeErr(w, r, internalErrMsg(r, err, "The identity could not be updated."))
		return
	}
	logger.InfoContext(r.Context(), "SSO identity updated", "account", username, "method", r.Method,
		"username", usernameFromContext(r), "event", "auth.sso.identity_updated")
	s.recordAccountAudit(r, "auth.sso.identity_updated", username, before, false)
	apierr.WriteJSON(w, r, logger, http.StatusOK, StatusUpdatedResponse{Status: "updated"})
}
