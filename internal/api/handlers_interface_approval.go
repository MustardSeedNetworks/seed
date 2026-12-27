package api

// handlers_interface_approval.go is the administrator's approval of host
// interfaces (D-SEED-128, ADR 0036): POST /interfaces/approvals records one,
// and requireApprovedInterface is the one check every operation that sends or
// captures on a host interface makes just before it opens it.

import (
	"cmp"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"slices"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/ifpolicy"
	"github.com/MustardSeedNetworks/roots/pkg/logsafe"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/qos"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/validation"
)

// maxApprovalBodySize caps an approval body: one interface name.
const maxApprovalBodySize = 4 << 10

// InterfaceApprovalRequest is the body of POST /api/v1/interfaces/approvals.
type InterfaceApprovalRequest struct {
	Name string `json:"name"`
}

// InterfaceApprovalResponse reports what the approval did: "added", or
// "present" when the interface was already approved.
type InterfaceApprovalResponse struct {
	Name    string `json:"name"`
	Outcome string `json:"outcome" jsonschema:"enum=added,enum=present"`
}

// hostAction is an operation that sends, captures or changes settings on a host
// interface,
// named by its i18n key so a refusal says which action needs the approval.
type hostAction string

const (
	actionCapture   hostAction = "errors.interfaceApproval.action.capture"
	actionDiscovery hostAction = "errors.interfaceApproval.action.discovery"
	actionDHCPLease hostAction = "errors.interfaceApproval.action.dhcpLease"
	actionDHCPRenew hostAction = "errors.interfaceApproval.action.dhcpRenew"
	actionTFTP      hostAction = "errors.interfaceApproval.action.tftp"
	actionVLAN      hostAction = "errors.interfaceApproval.action.vlan"
	actionAutotest  hostAction = "errors.interfaceApproval.action.autotest"
	actionMulticast hostAction = "errors.interfaceApproval.action.multicast"
	actionDSCP      hostAction = "errors.interfaceApproval.action.dscp"
	actionRogueDHCP hostAction = "errors.interfaceApproval.action.rogueDHCP"
	actionDHCPTimes hostAction = "errors.interfaceApproval.action.dhcpTimes"
	actionMDNS      hostAction = "errors.interfaceApproval.action.mdns"
	actionWiFi      hostAction = "errors.interfaceApproval.action.wifiCapture"
	actionSettings  hostAction = "errors.interfaceApproval.action.networkSettings"
	actionJoinWiFi  hostAction = "errors.interfaceApproval.action.wifiConnection"
)

// interfaceRefusal is nil when name is approved now, and otherwise the
// refusal for action: interface_not_approved, interface_not_found, or the
// approvals file's own fault. A fresh install has no approvals file, so it
// approves nothing until an administrator approves an interface. Only a name
// in the file passes: a pseudo-device such as libpcap's "any" is refused like
// any other, and a name this host does not have is refused as missing, since
// approving it is impossible.
func (s *Server) interfaceRefusal(loc *i18n.Localizer, name string, action hostAction) *apierr.Error {
	state, err := s.interfaces.Of(name)
	if err != nil {
		return s.approvalsUnreadable(loc, err)
	}
	if state == ifapproval.Approved {
		return nil
	}
	host, hostErr := ifpolicy.HostInterfaces()
	if hostErr == nil && !slices.Contains(host, name) {
		return apierr.New(apierr.InterfaceNotFound, loc.T("errors.network.interfaceNotFound"),
			loc.T("errors.network.interfaceNotFoundHint")).WithField("interface")
	}
	data := map[string]any{"interface": name, "action": loc.T(string(action))}
	hintKey := "errors.interfaceApproval.notApprovedOnPageHint"
	// Without the host's list the name is only the request's own.
	if command := ifapproval.Command("approve", name); command != "" && hostErr == nil {
		data["command"] = command
		hintKey = "errors.interfaceApproval.notApprovedHint"
	}
	message := "errors.interfaceApproval.notApproved"
	switch state {
	case ifapproval.NameOnly:
		message = "errors.interfaceApproval.approvedByName"
	case ifapproval.SameName:
		message, hintKey = "errors.interfaceApproval.sameName", "errors.interfaceApproval.sameNameHint"
	case ifapproval.Approved, ifapproval.NotPresent:
	}
	return apierr.New(apierr.InterfaceNotApproved,
		loc.TWithData(message, data),
		loc.TWithData(hintKey, data),
	).WithField("interface")
}

// requireApprovedInterface answers a request that would send or capture on
// an unapproved interface with the refusal, and reports whether the handler
// may go on.
func (s *Server) requireApprovedInterface(
	w http.ResponseWriter, r *http.Request, name string, action hostAction,
) bool {
	if refusal := s.interfaceRefusal(i18n.FromRequest(r), name, action); refusal != nil {
		writeErr(w, r, refusal)
		return false
	}
	return true
}

// validateInterface is [validation.ValidateInterface] for the interfaces s knows.
func (s *Server) validateInterface(name string) error {
	list := s.listInterfaces
	if list == nil {
		list = net.Interfaces
	}
	return validation.ValidateInterfaceIn(name, list)
}

// requireChangeTarget answers a request to change the settings of an interface
// with a refusal unless the request names it, it is approved, and it is still
// selected: the one the person saw when they confirmed. Nothing stands in for a
// missing name. Only the request is checked, so putting the earlier settings
// back after a failed change never waits for an approval.
func (s *Server) requireChangeTarget(
	w http.ResponseWriter, r *http.Request, name, selected string, action hostAction,
) bool {
	if err := s.validateInterface(name); err != nil {
		writeErr(w, r, interfaceNameErr(r, err, "interface"))
		return false
	}
	if !s.requireApprovedInterface(w, r, name, action) {
		return false
	}
	if name != selected {
		loc := i18n.FromRequest(r)
		writeErr(w, r, apierr.New(apierr.Precondition,
			loc.TWithData("errors.network.interfaceChanged", map[string]any{"interface": name}),
			loc.T("errors.network.interfaceChangedHint")).WithField("interface"))
		return false
	}
	return true
}

// requireScannableInterface is requireApprovedInterface for a wired scan: an
// approved interface must also be up, linked and holding an IPv4 address, or
// the scan is refused before it starts, naming the interface and the ones that
// would work, rather than failing inside the sweep behind a generic error.
func (s *Server) requireScannableInterface(
	w http.ResponseWriter, r *http.Request, name string, action hostAction,
) bool {
	if !s.requireApprovedInterface(w, r, name, action) {
		return false
	}
	if s.netManager() == nil {
		return true
	}
	if refusal := s.interfaceUnusable(i18n.FromRequest(r), name); refusal != nil {
		writeErr(w, r, refusal)
		return false
	}
	return true
}

// discoveryScanGate is the check every discovery sweep makes on its
// interface, whatever started it (a job, the scheduled rescan, a request): the
// interface must be approved, and up, linked and holding an IPv4 address. The
// refusal names the interface and the ones that would work, in place of the
// sweep failing deep inside on "no IPv4 address found".
func (s *Server) discoveryScanGate() func(string) error {
	approved := s.interfaceGate(actionDiscovery)
	return func(name string) error {
		if err := approved(name); err != nil {
			return err
		}
		if s.netManager() == nil {
			return nil
		}
		if refusal := s.interfaceUnusable(i18n.NewLocalizer(i18n.DefaultLanguage), name); refusal != nil {
			return refusal
		}
		return nil
	}
}

// interfaceGate is interfaceRefusal for work that runs outside a request (a
// job, a discovery sweep): the refusal is an error in the default language.
func (s *Server) interfaceGate(action hostAction) func(string) error {
	return func(name string) error {
		if refusal := s.interfaceRefusal(i18n.NewLocalizer(i18n.DefaultLanguage), name, action); refusal != nil {
			return refusal
		}
		return nil
	}
}

// backgroundInterfaceApproved reports whether a background listener may open
// iface. One that may not is skipped with a WARN naming the approval, never
// started on an interface no administrator approved.
func (s *Server) backgroundInterfaceApproved(listener, iface string, action hostAction) bool {
	err := s.interfaceGate(action)(iface)
	if err == nil {
		return true
	}
	logging.GetLogger().Warn("Background listener not started: its interface is not approved",
		"event", "interface.not_approved", "listener", listener,
		"interface", logsafe.String(iface), "error", err)
	return false
}

// jobInterfaceRefusal refuses, before a job is created, a capture or an
// AutoTest run on an interface no administrator approved, so the client gets
// the 403 rather than a job that fails a moment later. The job's handler
// checks again when it opens the interface.
func (s *Server) jobInterfaceRefusal(r *http.Request, req CreateJobRequest) *apierr.Error {
	loc := i18n.FromRequest(r)
	switch req.Kind {
	case packetCaptureJobKind:
		var params struct {
			Interface string `json:"interface"`
		}
		// Malformed params are the handler's to refuse, with its own error.
		_ = json.Unmarshal(req.Params, &params)
		return s.interfaceRefusal(loc, cmp.Or(params.Interface, s.currentInterface()), actionCapture)
	case autotestJobKind:
		return s.interfaceRefusal(loc, s.netManager().GetCurrentInterface(), actionAutotest)
	case multicastObserveJobKind, multicastListenJobKind:
		var params struct {
			Interface string `json:"interface"`
		}
		_ = json.Unmarshal(req.Params, &params)
		// No interface at all is the job's own error to report.
		if name := cmp.Or(params.Interface, s.currentInterface()); name != "" {
			return s.interfaceRefusal(loc, name, actionMulticast)
		}
	case qosSingleHostJobKind:
		var params qos.SingleHostRequest
		_ = json.Unmarshal(req.Params, &params)
		return s.qosRefusal(loc, params)
	}
	return nil
}

// qosRefusal refuses a single-host DSCP check unless both of its interfaces
// are approved: it sends out of one and captures on the other. A request
// missing one, or naming one twice, is the check's own error to report.
func (s *Server) qosRefusal(loc *i18n.Localizer, req qos.SingleHostRequest) *apierr.Error {
	if req.SendInterface == "" || req.CaptureInterface == "" || req.SendInterface == req.CaptureInterface {
		return nil
	}
	if refusal := s.interfaceRefusal(loc, req.SendInterface, actionDSCP); refusal != nil {
		return refusal
	}
	return s.interfaceRefusal(loc, req.CaptureInterface, actionDSCP)
}

// approvalsUnreadable is an approvals file Seed will not trust or cannot
// parse: nothing is approved until the operator fixes it.
func (s *Server) approvalsUnreadable(loc *i18n.Localizer, err error) *apierr.Error {
	if errors.Is(err, ifapproval.ErrAdaptersUnreadable) {
		return apierr.Wrap(err, apierr.Internal, loc.T("errors.network.refreshFailed"), loc.T(internalHintKey))
	}
	data := map[string]any{"path": s.interfaces.Path()}
	if errors.Is(err, ifpolicy.ErrUntrusted) {
		return apierr.Wrap(err, apierr.ConfigInvalid,
			loc.TWithData("errors.interfaceApproval.untrusted", data),
			loc.TWithData("errors.interfaceApproval.untrustedHint", data))
	}
	return apierr.Wrap(err, apierr.ConfigInvalid,
		loc.TWithData("errors.interfaceApproval.unreadable", data),
		loc.T("errors.interfaceApproval.unreadableHint"))
}

// handleInterfaceApproval records an administrator's approval of one host
// interface and applies it at once: every check reads the approvals file, so
// nothing restarts. The route's admin scope and requireStepUp have run.
func (s *Server) handleInterfaceApproval(w http.ResponseWriter, r *http.Request) {
	loc := i18n.FromRequest(r)
	var req InterfaceApprovalRequest
	if !decodeJSONStrict(w, r, &req, maxApprovalBodySize) {
		return
	}
	if err := s.validateInterface(req.Name); err != nil {
		writeErr(w, r, interfaceNameErr(r, err, "name"))
		return
	}
	// From here on the name is the host's own, not the request's.
	host, err := ifpolicy.HostInterfaces()
	i := slices.Index(host, req.Name)
	if err != nil || i < 0 {
		writeErr(w, r, localErr(r, apierr.InterfaceNotFound, "errors.network.interfaceNotFound",
			"errors.network.interfaceNotFoundHint").WithField("name"))
		return
	}
	name := host[i]

	user := usernameFromContext(r)
	before, _ := s.interfaces.Load()
	outcome, err := s.interfaces.Approve(r.Context(), name)
	if err != nil {
		logging.FromContext(r.Context()).WarnContext(r.Context(), "Interface approval not recorded",
			"event", "interface.approval_failed", "user", user,
			"interface", name, "error", err)
		writeErr(w, r, s.approvalFailure(loc, name, err))
		return
	}
	if outcome == ifpolicy.Added {
		after, _ := s.interfaces.Load()
		recordSettingsAudit(s, r, auditInterfaceApproved, "interface-approvals",
			interfaceApprovalAudit{Approved: before}, interfaceApprovalAudit{Approved: after})
	}
	logging.FromContext(r.Context()).InfoContext(r.Context(), "Interface approved",
		"event", "interface.approved", "user", user,
		"interface", name, "outcome", string(outcome), "client_ip", s.proxies.ClientIP(r))
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK,
		InterfaceApprovalResponse{Name: name, Outcome: string(outcome)})
}

// approvalFailure turns a failed approval into the next step: the exact
// command when this daemon cannot record approvals itself.
func (s *Server) approvalFailure(loc *i18n.Localizer, name string, err error) *apierr.Error {
	data := map[string]any{"command": ifapproval.Command("approve", name), "helper": ifapproval.HelperHint()}
	// hint is the text that names the command, or renamed for a name without one.
	hint := func(key, renamed string) string {
		if data["command"] == "" {
			key = renamed
		}
		return loc.TWithData(key, data)
	}
	if errors.Is(err, ifpolicy.ErrNeedsOperator) {
		next := hint("errors.interfaceApproval.cannotRecordHint", "errors.interfaceApproval.cannotRecordHintRename")
		if ifapproval.HelperHint() != "" {
			next = hint("errors.interfaceApproval.cannotRecordHelperHint",
				"errors.interfaceApproval.cannotRecordHelperHintRename")
		}
		return apierr.Wrap(err, apierr.PermissionDenied,
			loc.T("errors.interfaceApproval.cannotRecord"), next)
	}
	if refused, ok := errors.AsType[*ifpolicy.RefusedError](err); ok {
		if refused.Reply.Verdict == ifpolicy.VerdictNotFound {
			return apierr.Wrap(err, apierr.InterfaceNotFound, loc.T("errors.network.interfaceNotFound"),
				loc.T("errors.network.interfaceNotFoundHint")).WithField("name")
		}
		if refused.Reply.Verdict == ifpolicy.VerdictUntrusted {
			return s.approvalsUnreadable(loc, errors.Join(ifpolicy.ErrUntrusted, err))
		}
		data["reason"] = refused.Reply.Message
		return apierr.Wrap(err, apierr.Internal,
			loc.TWithData("errors.interfaceApproval.helperRefused", data),
			hint("errors.interfaceApproval.helperRefusedHint", "errors.interfaceApproval.helperRefusedHintRename"))
	}
	switch {
	case errors.Is(err, ifapproval.ErrNoAdapter):
		return apierr.Wrap(err, apierr.InterfaceNotFound, loc.T("errors.network.interfaceNotFound"),
			loc.T("errors.network.interfaceNotFoundHint")).WithField("name")
	case errors.Is(err, ifapproval.ErrSameName):
		data["interface"] = name
		return apierr.Wrap(err, apierr.Precondition, loc.TWithData("errors.interfaceApproval.sameName", data),
			loc.T("errors.interfaceApproval.sameNameHint")).WithField("name")
	case errors.Is(err, ifapproval.ErrNoGUID):
		return apierr.Wrap(err, apierr.Precondition, loc.T("errors.interfaceApproval.noGUID"),
			loc.T("errors.interfaceApproval.noGUIDHint")).WithField("name")
	case errors.Is(err, ifpolicy.ErrUntrusted), errors.Is(err, ifpolicy.ErrMalformed),
		errors.Is(err, ifapproval.ErrAdaptersUnreadable):
		return s.approvalsUnreadable(loc, err)
	case errors.Is(err, ifpolicy.ErrBusy):
		return apierr.Wrap(err, apierr.Unavailable,
			loc.T("errors.interfaceApproval.busy"), loc.T("errors.interfaceApproval.busyHint"))
	}
	return apierr.Wrap(err, apierr.Internal, loc.T("errors.interfaceApproval.recordFailed"), loc.T(internalHintKey))
}
