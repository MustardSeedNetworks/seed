package api

// /api/v1/polling-targets endpoints — Stage A5.3. Operators add
// devices to poll here; the SNMP poller picks them up on the next
// tick (Enabled=true) and the chain reconcilers fold the resulting
// observations into the topology graph.
//
//   GET    /api/v1/polling-targets         list (this session's client only)
//   POST   /api/v1/polling-targets         create
//   GET    /api/v1/polling-targets/{id}    fetch one
//   PUT    /api/v1/polling-targets/{id}    full update
//   DELETE /api/v1/polling-targets/{id}    delete
//   POST   /api/v1/polling-targets/{id}/poll  poll once now ("Test target")
//   POST   /api/v1/polling-targets/{id}/walk  walk one subtree (handlers_polling_target_walk.go)
//
// List is read-only; the mutating routes go through writeGated so
// only operator+ roles can add/edit/remove devices to poll. A create past
// the licence's target limit, or a chain naming a Pro collector below Pro,
// is a 422 (polling_entitlements.go).
//
// Every route is scoped to the client on the caller's session claim
// (internal/auth/client_context.go). There is no ?client_id filter and no
// clientId body field: the tenant is not something a caller gets to name, and
// a request that carries no claim is refused rather than defaulted. A target
// owned by another client is indistinguishable from one that does not exist.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/authlog"
	"github.com/MustardSeedNetworks/roots/pkg/logsafe"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/polling"
	snmppoller "github.com/MustardSeedNetworks/seed/internal/polling/snmp"
	"github.com/MustardSeedNetworks/seed/internal/polling/targets"
	"github.com/MustardSeedNetworks/seed/internal/validation"
)

const pollingTargetsPath = APIVersionPrefix + "/polling-targets"

// PollingTargetRequest is the request body for POST + PUT. Mirrors the
// repo struct minus the audit columns the server fills in.
type PollingTargetRequest struct {
	Name            string   `json:"name"`
	IPAddress       string   `json:"ipAddress"`
	SNMPVersion     string   `json:"snmpVersion,omitempty"`
	CredentialsID   string   `json:"credentialsId,omitempty"`
	PollIntervalSec int      `json:"pollIntervalSeconds,omitempty"`
	Enabled         bool     `json:"enabled"`
	CollectorChain  []string `json:"collectorChain,omitempty"`
}

// PollingTargetResponse is one polling target on the wire. It is built
// explicitly from the domain row so the wire format stays stable when DB
// columns evolve. Timestamps are RFC 3339 UTC; lastPolledAt is absent until
// the first poll, lastSuccessAt until the first successful one. addressUsable is false for
// an address stored before it was checked that Seed cannot poll.
type PollingTargetResponse struct {
	ID              string   `json:"id"`
	ClientID        string   `json:"clientId"`
	Name            string   `json:"name"`
	IPAddress       string   `json:"ipAddress"`
	AddressUsable   bool     `json:"addressUsable"`
	SNMPVersion     string   `json:"snmpVersion"`
	CredentialsID   string   `json:"credentialsId"`
	PollIntervalSec int      `json:"pollIntervalSeconds"`
	Enabled         bool     `json:"enabled"`
	CollectorChain  []string `json:"collectorChain"`
	// Rest is why a target that a scan found is not polled now, absent for one that is.
	Rest          polling.Rest `json:"rest,omitempty"          jsonschema:"enum=superseded,enum=unheard,enum=unmatched,enum=undecided,enum=router,enum=elsewhere"`
	LastStatus    string       `json:"lastStatus"`
	LastError     string       `json:"lastError"`
	LastPolledAt  string       `json:"lastPolledAt,omitempty"`
	LastSuccessAt string       `json:"lastSuccessAt,omitempty"`
	CreatedAt     string       `json:"createdAt"`
	UpdatedAt     string       `json:"updatedAt"`
}

// PollingTargetListResponse is the GET /polling-targets envelope.
type PollingTargetListResponse struct {
	Count   int                     `json:"count"`
	Targets []PollingTargetResponse `json:"targets"`
	// Limit is how many targets the licence covers, resting ones included, absent if it
	// covers any number. PastLimit is how many more the last scan found.
	Limit     int `json:"limit,omitempty"`
	PastLimit int `json:"pastLimit,omitempty"`
	// NeedsLicense is set while the targets are only kept, as polling needs a licence.
	NeedsLicense bool `json:"needsLicense,omitempty"`
}

// PollingTargetDeleteRequest names the targets to delete.
type PollingTargetDeleteRequest struct {
	IDs []string `json:"ids"`
}

// PollingTargetDeleteResponse says how many were deleted.
type PollingTargetDeleteResponse struct {
	Deleted int `json:"deleted"`
}

// handlePollingTargets routes the collection-level endpoint
// (GET list / POST create) — both share the same path so the mux
// dispatches by method here.
func (s *Server) handlePollingTargets(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.listPollingTargets(w, r)
	case http.MethodPost:
		s.createPollingTarget(w, r)
	default:
		writeMethodNotAllowed(w, r)
	}
}

// handlePollingTargetByID routes the resource-level endpoint
// (GET / PUT / DELETE) on /polling-targets/{targetId}.
func (s *Server) handlePollingTargetByID(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("targetId")
	switch r.Method {
	case http.MethodGet:
		s.getPollingTarget(w, r, id)
	case http.MethodPut:
		s.updatePollingTarget(w, r, id)
	case http.MethodDelete:
		s.deletePollingTarget(w, r, id)
	default:
		writeMethodNotAllowed(w, r)
	}
}

// callerClient resolves the session's client, or writes the denial and reports
// false. A request that cannot be attributed to a tenant is unauthenticated,
// not a request belonging to the default tenant.
func (s *Server) callerClient(w http.ResponseWriter, r *http.Request) (string, bool) {
	clientID, err := auth.ClientIDFromContext(r.Context())
	if err != nil {
		authlog.Forbidden(r.Context(), logging.FromContext(r.Context()).With("cause", "no client claim"), r,
			authlog.ReasonCredentials, s.proxies.ClientIP(r), "")
		writeErr(w, r, apierr.New(apierr.Unauthenticated, "Authentication required", "Sign in again, then retry."))
		return "", false
	}
	return clientID, true
}

func (s *Server) listPollingTargets(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	clientID, ok := s.callerClient(w, r)
	if !ok {
		return
	}
	list, err := s.pollingTargets.ListAll(r.Context(), clientID)
	if err != nil {
		writePollingError(w, r, err, "Failed to list polling targets")
		return
	}
	resp := PollingTargetListResponse{
		Count:   len(list),
		Targets: s.encodePollingTargets(list),
		Limit:   s.pollingTargetLimit(),

		NeedsLicense: s.pollingNeedsLicense,
	}
	if resp.Limit > 0 {
		resp.PastLimit = int(s.promotionHeld.Load())
	}
	apierr.WriteJSON(w, r, logger, http.StatusOK, resp)
}

func (s *Server) getPollingTarget(w http.ResponseWriter, r *http.Request, id string) {
	logger := logging.FromContext(r.Context())
	clientID, ok := s.callerClient(w, r)
	if !ok {
		return
	}
	target, err := s.pollingTargets.Get(r.Context(), clientID, id)
	if err != nil {
		writePollingError(w, r, err, "Failed to load target")
		return
	}
	apierr.WriteJSON(w, r, logger, http.StatusOK, s.encodePollingTarget(target))
}

func (s *Server) createPollingTarget(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	clientID, ok := s.callerClient(w, r)
	if !ok {
		return
	}
	in, err := decodePollingTargetInput(r)
	if err != nil {
		writeErr(
			w,
			r,
			apierr.New(
				apierr.InvalidInput,
				"The polling target is not valid: "+err.Error(),
				"Correct the target and resend it.",
			),
		)
		return
	}
	if feature, unlicensed := s.unlicensedCollectorFeature(in.CollectorChain); unlicensed {
		s.sendFeatureGate(w, r, feature)
		return
	}
	target := inputToTarget(in, "", clientID)
	if createErr := s.pollingTargets.Create(r.Context(), target); createErr != nil {
		if errors.As(createErr, new(targets.LimitError)) {
			s.sendFeatureGate(w, r, "estate_polling")
			return
		}
		writePollingError(w, r, createErr, "Failed to create target")
		return
	}
	logger.InfoContext(r.Context(), "Polling target added", "target_id", target.ID,
		"address", logsafe.String(target.IPAddress), "by", auth.UsernameFromContext(r.Context()))
	s.reloadSNMPPoller(r.Context())
	w.Header().Set("Location", pollingTargetsPath+"/"+target.ID)
	apierr.WriteJSON(w, r, logger, http.StatusOK, s.encodePollingTarget(target))
}

func (s *Server) updatePollingTarget(w http.ResponseWriter, r *http.Request, id string) {
	logger := logging.FromContext(r.Context())
	clientID, ok := s.callerClient(w, r)
	if !ok {
		return
	}
	in, err := decodePollingTargetInput(r)
	if err != nil {
		writeErr(
			w,
			r,
			apierr.New(
				apierr.InvalidInput,
				"The polling target is not valid: "+err.Error(),
				"Correct the target and resend it.",
			),
		)
		return
	}
	if feature, unlicensed := s.unlicensedCollectorFeature(in.CollectorChain); unlicensed {
		s.sendFeatureGate(w, r, feature)
		return
	}
	current, updErr := s.pollingTargets.Update(r.Context(), clientID, inputToTarget(in, id, clientID))
	if updErr != nil {
		writePollingError(w, r, updErr, "Failed to update target")
		return
	}
	s.reloadSNMPPoller(r.Context())
	apierr.WriteJSON(w, r, logger, http.StatusOK, s.encodePollingTarget(current))
}

func (s *Server) deletePollingTarget(w http.ResponseWriter, r *http.Request, id string) {
	clientID, ok := s.callerClient(w, r)
	if !ok {
		return
	}
	if err := s.pollingTargets.Delete(r.Context(), clientID, id); err != nil {
		writePollingError(w, r, err, "Failed to delete target")
		return
	}
	s.reloadSNMPPoller(r.Context())
	w.WriteHeader(http.StatusNoContent)
}

// handlePollingTargetsElsewhere deletes those of the named targets that rest because they
// were found on another network. The others stay: the network may have changed since the
// person saw the list. So do paused ones: a scan there would add the device again, enabled.
func (s *Server) handlePollingTargetsElsewhere(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	clientID, ok := s.callerClient(w, r)
	if !ok {
		return
	}
	var req PollingTargetDeleteRequest
	if !decodeJSONStrict(w, r, &req, MaxBodySizeJSON) {
		return
	}
	list, err := s.pollingTargets.ListAll(r.Context(), clientID)
	if err != nil {
		writePollingError(w, r, err, "Failed to list polling targets")
		return
	}
	defer s.reloadSNMPPoller(r.Context())
	deleted := 0
	for _, target := range list {
		if !target.Enabled || !slices.Contains(req.IDs, target.ID) || s.targetRest(target) != polling.RestElsewhere {
			continue
		}
		err = s.pollingTargets.Delete(r.Context(), clientID, target.ID)
		if errors.Is(err, targets.ErrNotFound) {
			continue // deleted by somebody else just now
		}
		if err != nil {
			writePollingError(w, r, err, "Failed to delete target")
			return
		}
		deleted++
	}
	logger.InfoContext(r.Context(), "Polling targets of other networks deleted",
		"targets", deleted, "by", auth.UsernameFromContext(r.Context()))
	apierr.WriteJSON(w, r, logger, http.StatusOK, PollingTargetDeleteResponse{Deleted: deleted})
}

// handlePollingTargetEverywhere makes a target that a scan added a person's own.
func (s *Server) handlePollingTargetEverywhere(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	clientID, ok := s.callerClient(w, r)
	if !ok {
		return
	}
	target, err := s.pollingTargets.AskEverywhere(r.Context(), clientID, r.PathValue("targetId"))
	if err != nil {
		writePollingError(w, r, err, "Failed to update target")
		return
	}
	logger.InfoContext(r.Context(), "Polling target is asked on every network", "target_id", target.ID,
		"address", target.IPAddress, "by", auth.UsernameFromContext(r.Context()))
	s.reloadSNMPPoller(r.Context())
	apierr.WriteJSON(w, r, logger, http.StatusOK, s.encodePollingTarget(target))
}

// pollNowTimeout bounds a "Test target" run. A healthy device answers the
// default chain in a second or two; an unreachable one would otherwise hold the
// request for every collector's timeout and retries in turn.
const pollNowTimeout = 20 * time.Second

// handlePollingTargetPoll runs the target's chain once and answers the target
// as it now reads. A failed poll is still a 200: the poll ran, and its reason
// is in lastError, the same place a scheduled failure puts it.
func (s *Server) handlePollingTargetPoll(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	clientID, ok := s.callerClient(w, r)
	if !ok {
		return
	}
	id := r.PathValue("targetId")
	target, err := s.pollingTargets.Get(r.Context(), clientID, id)
	if err != nil {
		writePollingError(w, r, err, "Failed to load target")
		return
	}
	if s.pollingNeedsLicense {
		needs := minTierForEngine(s.snmpPoller.Name())
		writeErr(w, r, apierr.New(apierr.Precondition,
			i18n.FromRequest(r).T("errors.license.pollingNotLicensed"), s.upgradeHint(r, needs)))
		return
	}
	if s.snmpPoller == nil {
		writeErr(w, r, pollerNotRunningErr(nil))
		return
	}
	if s.refuseResting(w, r, target) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), pollNowTimeout)
	defer cancel()
	if pollErr := s.snmpPoller.PollNow(ctx, target); pollErr != nil {
		if errors.Is(pollErr, snmppoller.ErrNotRunning) {
			writeErr(w, r, pollerNotRunningErr(pollErr))
			return
		}
		if errors.Is(pollErr, snmppoller.ErrResting) && s.refuseResting(w, r, target) {
			return // the network was left just now
		}
		writeErr(w, r, apierr.Wrap(
			pollErr,
			apierr.Unreachable,
			"The target did not answer the poll.",
			"Check the address, SNMP version and credentials on the target, and that the device is reachable from this host.",
		))
		return
	}
	polled, err := s.pollingTargets.Get(r.Context(), clientID, id)
	if err != nil {
		writePollingError(w, r, err, "Failed to load target")
		return
	}
	apierr.WriteJSON(w, r, logger, http.StatusOK, s.encodePollingTarget(polled))
}

func pollerNotRunningErr(cause error) *apierr.Error {
	return apierr.Wrap(cause, apierr.Unavailable, "The SNMP poller is not running, so the target cannot be polled now.",
		"The service log from startup names why; fix it, then restart the service.")
}

// writePollingError maps a polling-targets use-case error to its HTTP status: the
// store unwired → 503 (the prior "Database not initialized"), a missing target →
// 404, a repo validation error → 400 with its message, anything else → 500.
func writePollingError(w http.ResponseWriter, r *http.Request, err error, genericMsg string) {
	var ve targets.ValidationError
	var taken targets.AddressTakenError
	switch {
	case errors.Is(err, targets.ErrInvalidAddress):
		writeErr(w, r, localErr(r, apierr.InvalidInput,
			"errors.pollingTarget.invalidAddress",
			"errors.pollingTarget.invalidAddressHint").WithField("ipAddress"))
	case errors.Is(err, targets.ErrUnavailable):
		writeErr(w, r, errDBNotOpen("Polling targets are unavailable: the database is not open"))
	case errors.Is(err, targets.ErrNotFound):
		writeErr(
			w,
			r,
			apierr.New(
				apierr.NotFound,
				"Target not found",
				"Check the id against the polling targets list; the target may have been deleted.",
			),
		)
	case errors.As(err, &taken):
		writeErr(w, r, apierr.New(apierr.Conflict,
			"The polling target "+strconv.Quote(taken.Name)+" already has this address",
			"Edit that target, or delete it first."))
	case errors.As(err, &ve):
		writeErr(
			w,
			r,
			apierr.New(
				apierr.InvalidInput,
				"The polling target is not valid: "+ve.Msg,
				"Correct the target and resend it.",
			),
		)
	default:
		writeErr(w, r, internalErrMsg(r, err, genericMsg))
	}
}

// decodePollingTargetInput parses the JSON body. Returns a 400-
// shaped error for malformed payloads.
func decodePollingTargetInput(r *http.Request) (*PollingTargetRequest, error) {
	var in PollingTargetRequest
	if r.Body == nil {
		return nil, errors.New("body required")
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return nil, errors.New("invalid JSON body: " + err.Error())
	}
	if in.Name == "" {
		return nil, errors.New("'name' required")
	}
	if in.IPAddress == "" {
		return nil, errors.New("'ipAddress' required")
	}
	return &in, nil
}

// inputToTarget maps the wire shape into the domain struct. id ==
// "" means "let the repo generate one" (Create); a non-empty id is
// used for Update. The owning client comes from the caller's session, never
// from the body — PollingTargetRequest has no field for it, and the decoder
// rejects unknown fields, so a request that tries to name a tenant gets a 400.
func inputToTarget(in *PollingTargetRequest, id, clientID string) *polling.Target {
	return &polling.Target{
		ID:              id,
		ClientID:        clientID,
		Name:            in.Name,
		IPAddress:       strings.TrimSpace(in.IPAddress),
		SNMPVersion:     in.SNMPVersion,
		CredentialsID:   in.CredentialsID,
		PollIntervalSec: in.PollIntervalSec,
		Enabled:         in.Enabled,
		CollectorChain:  in.CollectorChain,
	}
}

// encodePollingTarget shapes the domain row into its wire form. A row whose
// stored chain is empty answers [] rather than null.
func (s *Server) encodePollingTarget(t *polling.Target) PollingTargetResponse {
	chain := t.CollectorChain
	if chain == nil {
		chain = []string{}
	}
	return PollingTargetResponse{
		ID:              t.ID,
		ClientID:        t.ClientID,
		Name:            t.Name,
		IPAddress:       t.IPAddress,
		AddressUsable:   validation.IsValidTargetHost(t.IPAddress),
		SNMPVersion:     t.SNMPVersion,
		CredentialsID:   t.CredentialsID,
		PollIntervalSec: t.PollIntervalSec,
		Enabled:         t.Enabled,
		CollectorChain:  chain,
		Rest:            s.targetRest(t),
		LastStatus:      t.LastStatus,
		LastError:       t.LastError,
		LastPolledAt:    formatTime(t.LastPolledAt),
		LastSuccessAt:   formatTime(t.LastSuccessAt),
		CreatedAt:       formatTime(t.CreatedAt),
		UpdatedAt:       formatTime(t.UpdatedAt),
	}
}

func (s *Server) encodePollingTargets(targets []*polling.Target) []PollingTargetResponse {
	out := make([]PollingTargetResponse, 0, len(targets))
	for _, t := range targets {
		out = append(out, s.encodePollingTarget(t))
	}
	return out
}
