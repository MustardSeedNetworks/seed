package api

// /api/v1/device-credentials endpoints — #1799. The vault is the only
// production device credential store (SNMP for polling, SSH for configuration
// backup, WinRM for Windows inventory); this is how an operator fills it.
//
//   GET    /api/v1/device-credentials         list (this session's client only)
//   POST   /api/v1/device-credentials         create
//   GET    /api/v1/device-credentials/{id}    fetch one
//   PUT    /api/v1/device-credentials/{id}    full update
//   DELETE /api/v1/device-credentials/{id}    delete
//
// Secrets are write-only. A request carries plaintext; no response ever does.
// polling.Credentials marks every ciphertext field `json:"-"`, so the redaction
// is a property of the type rather than something each handler remembers.
//
// Mutating routes are operator+, matching /polling-targets: a credential is
// polling configuration, and an operator who can add targets but not the
// credentials they reference cannot do the job. User management stays admin.
//
// Every route is scoped to the client on the caller's session claim. There is
// no ?client_id filter and no clientId body field: a credential owned by
// another client is indistinguishable from one that does not exist.

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/polling"
	"github.com/MustardSeedNetworks/seed/internal/polling/credentials"
)

const deviceCredentialsPath = APIVersionPrefix + "/device-credentials"

// DeviceCredentialRequest is the request body for POST and PUT.
//
// The secret fields are the only place plaintext appears in this package. They
// are write-only: there is no response type that carries them, and the domain
// type cannot serialise them.
type DeviceCredentialRequest struct {
	Name         string `json:"name"`
	Community    string `json:"community,omitempty"`
	V3User       string `json:"snmpV3User,omitempty"`
	V3AuthSecret string `json:"snmpV3AuthSecret,omitempty"`
	V3PrivSecret string `json:"snmpV3PrivSecret,omitempty"`
	V3AuthProto  string `json:"snmpV3AuthProto,omitempty"`
	V3PrivProto  string `json:"snmpV3PrivProto,omitempty"`
	SSHUser      string `json:"sshUser,omitempty"`
	SSHPassword  string `json:"sshPassword,omitempty"`
	// WinRMUser is DOMAIN\user, user@domain, or a local account name.
	WinRMUser     string `json:"winrmUser,omitempty"`
	WinRMPassword string `json:"winrmPassword,omitempty"`
}

// DeviceCredentialListResponse is the GET /device-credentials envelope.
type DeviceCredentialListResponse struct {
	Count       int                    `json:"count"`
	Credentials []*polling.Credentials `json:"credentials"`
}

// credentialIDPattern is the shape the repository generates: "cred-" and
// twelve hex characters.
var credentialIDPattern = regexp.MustCompile(`^cred-[0-9a-f]{12}$`)

// validCredentialID rejects anything the server did not generate.
//
// The id arrives from the URL path, so it is caller-controlled. Validating the
// shape is worth doing on its own — a lookup for a malformed id can only miss —
// but it is also what makes the id safe to put in a log line: an unvalidated
// value could carry newlines and forge log entries (CodeQL js/log-injection on
// the first revision of this file).
func validCredentialID(id string) bool {
	return credentialIDPattern.MatchString(id)
}

// handleDeviceCredentials routes the collection endpoint (GET / POST).
func (s *Server) handleDeviceCredentials(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.listDeviceCredentials(w, r)
	case http.MethodPost:
		s.saveDeviceCredential(w, r, "")
	default:
		writeMethodNotAllowed(w, r)
	}
}

// handleDeviceCredentialByID routes the resource endpoint (GET / PUT / DELETE)
// on /device-credentials/{credentialId}.
func (s *Server) handleDeviceCredentialByID(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("credentialId")
	if !validCredentialID(id) {
		writeErr(
			w,
			r,
			apierr.New(
				apierr.InvalidInput,
				"Missing or invalid credential id",
				"Use an id from the device credentials list.",
			),
		)
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.getDeviceCredential(w, r, id)
	case http.MethodPut:
		s.saveDeviceCredential(w, r, id)
	case http.MethodDelete:
		s.deleteDeviceCredential(w, r, id)
	default:
		writeMethodNotAllowed(w, r)
	}
}

func (s *Server) listDeviceCredentials(w http.ResponseWriter, r *http.Request) {
	clientID, ok := s.callerClient(w, r)
	if !ok {
		return
	}
	if s.deviceCredentials == nil {
		writeCredentialError(w, r, credentials.ErrUnavailable)
		return
	}
	list, err := s.deviceCredentials.List(r.Context(), clientID)
	if err != nil {
		logging.FromContext(r.Context()).ErrorContext(r.Context(),
			"list device_credentials failed", "error", err)
		writeCredentialError(w, r, err)
		return
	}
	if list == nil {
		list = []*polling.Credentials{}
	}
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, DeviceCredentialListResponse{
		Count:       len(list),
		Credentials: list,
	})
}

func (s *Server) getDeviceCredential(w http.ResponseWriter, r *http.Request, id string) {
	clientID, ok := s.callerClient(w, r)
	if !ok {
		return
	}
	if s.deviceCredentials == nil {
		writeCredentialError(w, r, credentials.ErrUnavailable)
		return
	}
	c, err := s.deviceCredentials.Get(r.Context(), clientID, id)
	if err != nil {
		writeCredentialError(w, r, err)
		return
	}
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, c)
}

// saveDeviceCredential handles both POST (id == "") and PUT.
func (s *Server) saveDeviceCredential(w http.ResponseWriter, r *http.Request, id string) {
	clientID, ok := s.callerClient(w, r)
	if !ok {
		return
	}
	if s.deviceCredentials == nil {
		writeCredentialError(w, r, credentials.ErrUnavailable)
		return
	}

	var in DeviceCredentialRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeErr(
			w,
			r,
			apierr.New(
				apierr.InvalidInput,
				"The request body is not valid JSON.",
				"Send a JSON object with the credential fields.",
			),
		)
		return
	}
	action, before := auditDeviceSignInCreated, (*polling.Credentials)(nil)
	if id != "" {
		// For the audit entry, which needs the old values. Save itself keeps to
		// the client.
		var err error
		if before, err = s.deviceCredentials.Get(r.Context(), clientID, id); err != nil {
			writeCredentialError(w, r, err)
			return
		}
		action = auditDeviceSignInUpdated
	}
	// A blank id on POST means create; the repository generates it, so a
	// caller cannot choose its own and collide with another tenant's.
	saved, err := s.deviceCredentials.Save(r.Context(), credentials.Input{
		ID:              id,
		ClientID:        clientID,
		Name:            in.Name,
		Community:       in.Community,
		V3User:          in.V3User,
		V3AuthSecret:    in.V3AuthSecret,
		V3PrivSecret:    in.V3PrivSecret,
		SNMPv3AuthProto: in.V3AuthProto,
		SNMPv3PrivProto: in.V3PrivProto,
		SSHUser:         in.SSHUser,
		SSHPassword:     in.SSHPassword,
		WinRMUser:       in.WinRMUser,
		WinRMPassword:   in.WinRMPassword,
	})
	if err != nil {
		// No credential_id field: the logging middleware already records
		// r.URL.Path, which is where the id came from. And no request body —
		// it is the one place in this package that holds plaintext secrets.
		logging.FromContext(r.Context()).WarnContext(r.Context(),
			"save device_credential failed",
			"event", "credential.save.failed")
		writeCredentialError(w, r, err)
		return
	}
	s.recordDeviceCredentialAudit(r, action, before, saved)
	// Devices already found were asked with the credentials that existed
	// then; the new one reaches them only if they are asked again. A server
	// built for credential storage alone has no profiler, and an SSH or
	// WinRM login is not something SNMP profiling can use.
	isSNMP := saved.Kind == polling.CredentialKindV2c || saved.Kind == polling.CredentialKindV3
	if s.profiler != nil && isSNMP {
		s.profiler.ReprofileSNMPSilent()
	}
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, saved)
}

func (s *Server) deleteDeviceCredential(w http.ResponseWriter, r *http.Request, id string) {
	clientID, ok := s.callerClient(w, r)
	if !ok {
		return
	}
	if s.deviceCredentials == nil {
		writeCredentialError(w, r, credentials.ErrUnavailable)
		return
	}
	before, err := s.deviceCredentials.Get(r.Context(), clientID, id)
	if errors.Is(err, credentials.ErrNotFound) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err != nil {
		writeCredentialError(w, r, err)
		return
	}
	if err = s.deviceCredentials.Delete(r.Context(), clientID, id); err != nil {
		writeCredentialError(w, r, err)
		return
	}
	s.recordDeviceCredentialAudit(r, auditDeviceSignInDeleted, before, nil)
	w.WriteHeader(http.StatusNoContent)
}

// deviceCredentialAudit is a device credential in the audit log. A new field of
// [polling.Credentials] stays out until it is added here.
type deviceCredentialAudit struct {
	Name            string `json:"name"`
	Kind            string `json:"kind"`
	SecurityLevel   string `json:"securityLevel,omitempty"`
	SNMPv3User      string `json:"snmpV3User,omitempty"`
	SNMPv3AuthProto string `json:"snmpV3AuthProto,omitempty"`
	SNMPv3PrivProto string `json:"snmpV3PrivProto,omitempty"`
	SSHUser         string `json:"sshUser,omitempty"`
	WinRMUser       string `json:"winrmUser,omitempty"`
}

func toDeviceCredentialAudit(c *polling.Credentials) deviceCredentialAudit {
	return deviceCredentialAudit{
		Name: c.Name, Kind: c.Kind, SecurityLevel: c.SecurityLevel,
		SNMPv3User: c.SNMPv3User, SNMPv3AuthProto: c.SNMPv3AuthProto, SNMPv3PrivProto: c.SNMPv3PrivProto,
		SSHUser: c.SSHUser, WinRMUser: c.WinRMUser,
	}
}

// recordDeviceCredentialAudit is recordAudit for a device credential. before is
// nil for a new one, after for a deleted one.
func (s *Server) recordDeviceCredentialAudit(r *http.Request, action string, before, after *polling.Credentials) {
	var (
		id, old, current = "", any(nil), any(nil)
		was, is          []config.StoredCredential
	)
	if before != nil {
		id, old, was = before.ID, toDeviceCredentialAudit(before), deviceCredentialSecrets(before)
	}
	if after != nil {
		id, current, is = after.ID, toDeviceCredentialAudit(after), deviceCredentialSecrets(after)
	}
	s.recordAudit(r, action, auditResourceDeviceSignIn, id, old, current, s.credentialChanges(was, is)...)
}

func deviceCredentialSecrets(c *polling.Credentials) []config.StoredCredential {
	return config.OnlySet([]config.StoredCredential{
		{Field: "snmpCommunity", Value: c.SNMPCommunityCT},
		{Field: "snmpAuthSecret", Value: c.SNMPv3AuthCT},
		{Field: "snmpPrivSecret", Value: c.SNMPv3PrivCT},
		{Field: "sshPassword", Value: c.SSHPasswordCT},
		{Field: "winrmPassword", Value: c.WinRMPasswordCT},
	})
}

// writeCredentialError maps the use-case's sentinels onto status codes.
//
// In-use is 409 rather than 400: the request is well-formed and the caller is
// authorised; the conflict is with a polling, backup or inventory target that
// still references the credential, and deleting it anyway would leave that target
// unable to authenticate.
func writeCredentialError(w http.ResponseWriter, r *http.Request, err error) {
	var ve credentials.ValidationError
	switch {
	case errors.As(err, &ve):
		writeErr(w, r, apierr.New(apierr.InvalidInput, ve.Msg, "Correct the request as described and send it again."))
	case errors.Is(err, config.ErrSealedInput):
		writeErr(w, r, errSealedInput())
	case errors.Is(err, credentials.ErrNotFound), errors.Is(err, polling.ErrCredentialsNotFound):
		writeErr(
			w,
			r,
			apierr.New(
				apierr.NotFound,
				"Credential not found",
				"Refresh the credentials list; it may have been deleted.",
			),
		)
	case errors.Is(err, credentials.ErrInUse):
		writeErr(
			w,
			r,
			apierr.New(
				apierr.Conflict,
				"Credential is still referenced by a polling, backup or inventory target.",
				"Point those targets at another credential or delete them, then delete this credential.",
			),
		)
	case errors.Is(err, credentials.ErrUnavailable):
		writeErr(
			w,
			r,
			apierr.New(
				apierr.Unavailable,
				"Credential store unavailable",
				i18n.FromRequest(r).T("errors.service.notAvailableHint"),
			),
		)
	default:
		writeErr(w, r, internalErrMsg(r, err, "The credential request failed."))
	}
}
