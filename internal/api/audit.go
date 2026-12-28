package api

import (
	"context"
	"net/http"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// auditResourceSettings is the audit_log resource_type of a settings change.
const auditResourceSettings = "settings"

// auditResourceDevice is the audit_log resource_type of a change to one
// discovered device.
const auditResourceDevice = "device"

// A device credential in the audit log, by ID.
const (
	auditResourceDeviceSignIn = "device_credential"
	auditDeviceSignInCreated  = "device_credential.created"
	auditDeviceSignInUpdated  = "device_credential.updated"
	auditDeviceSignInDeleted  = "device_credential.deleted"
)

// auditResourceUser is the audit_log resource_type of a change to an account, by
// username.
const auditResourceUser = "user"

// An API token in the audit log, by ID. Exported for `seed token`, which makes
// the same changes from the host.
const (
	AuditResourceToken = "token"
	AuditPATCreated    = "auth.token.created"
	AuditPATRevoked    = "auth.token.revoked"
)

// settingsAction is the action of a settings change. T is what the audit log
// stores of the settings, which TestAuditedFieldsHoldNoSecret goes through.
type settingsAction[T any] string

const (
	auditCableUpdated           settingsAction[config.CableTestConfig]           = "config.cable.updated"
	auditConfigRestored         settingsAction[RestoreAudit]                     = "config.restored"
	auditDevicesUpdated         settingsAction[NetworkDiscoverySettingsResponse] = "config.devices.updated"
	auditDiscoveryUpdated       settingsAction[DiscoveryOptionsResponse]         = "config.discovery.updated"
	auditGuestAuditUpdated      settingsAction[config.GuestNetworkAuditConfig]   = "config.guest_audit.updated"
	auditInterfaceApproved      settingsAction[interfaceApprovalAudit]           = "interface.approved"
	auditInterfaceUpdated       settingsAction[InterfaceSelectionResponse]       = "config.interface.updated"
	auditIPKept                 settingsAction[IPKeepRequest]                    = "config.ip.kept"
	auditIPReset                settingsAction[IPSettingsRequest]                = "config.ip.reset"
	auditIPTrialEnded           settingsAction[IPSettingsRequest]                = "config.ip.trial_ended"
	auditIPUpdated              settingsAction[IPSettingsRequest]                = "config.ip.updated"
	auditLifecycleFeedUpdated   settingsAction[LifecycleFeedResponse]            = "lifecycle.feed.updated"
	auditMerakiUpdated          settingsAction[IntegrationSettingsResponse]      = "integrations.meraki.updated"
	auditMonitoredUpdated       settingsAction[SetMonitoredInterfacesRequest]    = "config.interfaces_monitored.updated"
	auditMTUUpdated             settingsAction[mtuAudit]                         = "config.mtu.updated"
	auditPaloAltoUpdated        settingsAction[IntegrationSettingsResponse]      = "integrations.paloalto.updated"
	auditProbesUpdated          settingsAction[TestsSettingsResponse]            = "config.probes.updated"
	auditProblemsUpdated        settingsAction[discovery.ProblemThresholds]      = "config.problems.updated"
	auditRogueDHCPUpdated       settingsAction[RogueDHCPConfigResponse]          = "config.rogue_dhcp.updated"
	auditSettingsUpdated        settingsAction[settingsAudit]                    = "config.settings.updated"
	auditSNMPUpdated            settingsAction[SNMPSettingsResponse]             = "config.snmp.updated"
	auditSSOUpdated             settingsAction[SSOSettingsResponse]              = "config.sso.updated"
	auditUpdateSettingsChanged  settingsAction[UpdateSettings]                   = "update.settings_changed"
	auditVulnerabilitiesUpdated settingsAction[VulnerabilitySettings]            = "config.vulnerabilities.updated"
	auditWiFiUpdated            settingsAction[WiFiSettingsResponse]             = "config.wifi.updated"
)

// interfaceApprovalAudit is whether an interface is approved in the audit log.
type interfaceApprovalAudit struct {
	Approved []string `json:"approved"`
}

// mtuAudit is an interface's MTU in the audit log.
type mtuAudit struct {
	Interface string `json:"interface"`
	MTU       int    `json:"mtu"`
}

// recordSettingsAudit is recordAudit for a settings change. A change that can
// touch a stored credential passes what [Server.watchCredentials] found.
func recordSettingsAudit[T any](
	s *Server, r *http.Request, action settingsAction[T], resourceID string, before, after T,
	changed ...config.CredentialChange,
) {
	s.recordAudit(r, string(action), auditResourceSettings, resourceID, before, after, changed...)
}

// watchCredentials notes the credentials in the settings and returns what to call
// after a change to learn which of them it changed.
func (s *Server) watchCredentials() func() []config.CredentialChange {
	stored := func() []config.StoredCredential {
		s.config.RLock()
		defer s.config.RUnlock()
		return s.config.StoredCredentials()
	}
	before := stored()
	return func() []config.CredentialChange { return s.credentialChanges(before, stored()) }
}

func (s *Server) credentialChanges(before, after []config.StoredCredential) []config.CredentialChange {
	return config.CredentialChanges(before, after, func(sealed string) (string, error) {
		keyring, err := s.config.CredentialKeyring()
		if err != nil {
			return "", err
		}
		return keyring.DecryptValue(sealed)
	})
}

// accountAudit is an account in the audit log: what the API serves, and
// whether the change set a new password.
type accountAudit struct {
	UserResponse

	PasswordChanged bool `json:"passwordChanged,omitempty"`
}

// recordAccountAudit is recordAudit for a change to the account username. It
// reads the account back for the after value; before is nil for a new account.
func (s *Server) recordAccountAudit(
	r *http.Request, action, username string, before *users.User, passwordChanged bool,
) {
	var old, current any
	if before != nil {
		old = accountAudit{UserResponse: toUserResponse(before)}
	}
	if after, err := s.identityUsers.Get(r.Context(), username); err == nil {
		current = accountAudit{UserResponse: toUserResponse(after), PasswordChanged: passwordChanged}
	}
	s.recordAudit(r, action, auditResourceUser, username, old, current)
}

// recordAudit writes a change the request made to the audit log (seed#3115).
// before and after must be the masked read views the API serves, never the
// request body; nil is the missing side of a create or a delete. A request with
// no session, such as host-token recovery, is recorded with no user. A failed
// write is logged and does not fail the request: the change has already been
// applied.
func (s *Server) recordAudit(
	r *http.Request, action, resourceType, resourceID string, before, after any, changed ...config.CredentialChange,
) {
	if s.auditLog == nil {
		return
	}
	ctx := r.Context()
	if err := s.auditLog(ctx, app.AuditRecord{
		Action:       action,
		User:         usernameFromContext(r),
		ResourceType: resourceType,
		ResourceID:   resourceID,
		Before:       before,
		After:        after,
		Credentials:  changed,
		IPAddress:    s.proxies.ClientIP(r),
		UserAgent:    r.UserAgent(),
	}); err != nil {
		logging.FromContext(ctx).WarnContext(ctx, "audit write failed", "action", action, "error", err)
	}
}

// auditLicense records the licence this start loaded if it is not the one the
// last start did.
func (s *Server) auditLicense(ctx context.Context) {
	free := app.LicenseAudit{Tier: license.TierFree.String()}
	current := app.LicenseAudit{
		Tier:     license.EffectiveTier(s.licenseMgr).String(),
		Inactive: license.ReasonUnavailable,
	}
	if s.licenseMgr != nil {
		current.Inactive = license.InactiveReason(s.licenseMgr)
		if st := s.licenseMgr.GetState(); st != nil {
			current.Trial, current.ExpiresAt = st.IsTrialMode, st.ExpiresAt
		}
	}
	if err := app.RecordLicenseChange(ctx, s.persistence, free, current); err != nil {
		logging.GetLogger().WarnContext(ctx, "audit write failed", "action", "license.changed", "error", err)
	}
}
