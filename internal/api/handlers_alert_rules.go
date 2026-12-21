package api

// /api/v1/alert-rules — Stage A5.10. The listener alert rules. The rows are
// the whole rule set: the built-ins are rows seeded by migration 00049
// (D-SEED-172), so POST adds a rule beside them and PUT on the collection
// replaces every rule, the built-ins included. A rule with a groupId fires
// only for events from that device group's members (P-D10); the group must be
// one of the caller's own.
//
//   GET    /api/v1/alert-rules            list (filter ?enabled_only)
//   POST   /api/v1/alert-rules            create (operator)
//   PUT    /api/v1/alert-rules            replace the whole set (admin)
//   GET    /api/v1/alert-rules/{id}       fetch one
//   PUT    /api/v1/alert-rules/{id}       full update
//   DELETE /api/v1/alert-rules/{id}       delete

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/alerts/rules"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

const alertRulesPath = APIVersionPrefix + "/alert-rules"

// AlertRuleRequest is the request body for POST + PUT. Mirrors the
// repo struct minus the audit columns.
type AlertRuleRequest struct {
	Name                 string `json:"name"`
	Enabled              bool   `json:"enabled"`
	MatchKind            string `json:"matchKind,omitempty"`
	MatchSeverity        string `json:"matchSeverity,omitempty"`
	MatchPayloadContains string `json:"matchPayloadContains,omitempty"`
	AlertType            string `json:"alertType"`
	AlertSeverity        string `json:"alertSeverity"`
	AlertTitle           string `json:"alertTitle"`
	AlertMessage         string `json:"alertMessage"`
	WindowSeconds        int    `json:"windowSeconds,omitempty"`
	ThresholdCount       int    `json:"thresholdCount,omitempty"`
	GroupID              string `json:"groupId,omitempty"`
}

// AlertRuleResponse is one alert rule on the wire. Every field is always
// sent; an empty match filter matches everything. Timestamps are RFC 3339 UTC.
type AlertRuleResponse struct {
	ID                   int64  `json:"id"`
	Name                 string `json:"name"`
	Enabled              bool   `json:"enabled"`
	MatchKind            string `json:"matchKind"`
	MatchSeverity        string `json:"matchSeverity"`
	MatchPayloadContains string `json:"matchPayloadContains"`
	AlertType            string `json:"alertType"`
	AlertSeverity        string `json:"alertSeverity"`
	AlertTitle           string `json:"alertTitle"`
	AlertMessage         string `json:"alertMessage"`
	WindowSeconds        int    `json:"windowSeconds"`
	ThresholdCount       int    `json:"thresholdCount"`
	GroupID              string `json:"groupId"`
	CreatedAt            string `json:"createdAt"`
	UpdatedAt            string `json:"updatedAt"`
}

// AlertRuleSetRequest is the PUT /alert-rules body: the whole rule set, in
// the shape GET returns, so a listed set can be sent back as it came. count
// and each rule's id and timestamps are read and ignored.
type AlertRuleSetRequest struct {
	Count int                `json:"count,omitempty"`
	Rules []AlertRuleSetItem `json:"rules"`
}

// AlertRuleSetItem is one rule of a PUT /alert-rules set.
type AlertRuleSetItem struct {
	AlertRuleRequest

	ID        int64  `json:"id,omitempty"`
	CreatedAt string `json:"createdAt,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

// AlertRuleListResponse is the GET /alert-rules envelope.
type AlertRuleListResponse struct {
	Count int                 `json:"count"`
	Rules []AlertRuleResponse `json:"rules"`
}

func (s *Server) handleAlertRules(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.listAlertRules(w, r)
	case http.MethodPost:
		s.createAlertRule(w, r)
	case http.MethodPut:
		s.replaceAlertRules(w, r)
	default:
		writeMethodNotAllowed(w, r)
	}
}

// handleAlertRuleByID routes the resource endpoint (GET / PUT / DELETE) on
// /alert-rules/{ruleId}.
func (s *Server) handleAlertRuleByID(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("ruleId"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(
			w,
			r,
			apierr.New(apierr.InvalidInput, "Rule id must be a positive integer", "Use the id of a rule from the alert rules list.").
				WithField("ruleId"),
		)
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.getAlertRule(w, r, id)
	case http.MethodPut:
		s.updateAlertRule(w, r, id)
	case http.MethodDelete:
		s.deleteAlertRule(w, r, id)
	default:
		writeMethodNotAllowed(w, r)
	}
}

func (s *Server) listAlertRules(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	if !s.alertRules.Available() {
		writeErr(w, r, errDBNotOpen("Alert rules are unavailable: the database is not open"))
		return
	}
	enabledOnly := r.URL.Query().Get("enabled_only") == "true"
	ruleList, err := s.alertRules.List(r.Context(), enabledOnly)
	if err != nil {
		writeErr(w, r, internalErrMsg(r, err, "Alert rules could not be listed"))
		return
	}
	apierr.WriteJSON(w, r, logger, http.StatusOK, AlertRuleListResponse{
		Count: len(ruleList),
		Rules: encodeAlertRules(ruleList),
	})
}

func (s *Server) getAlertRule(w http.ResponseWriter, r *http.Request, id int64) {
	logger := logging.FromContext(r.Context())
	if !s.alertRules.Available() {
		writeErr(w, r, errDBNotOpen("Alert rules are unavailable: the database is not open"))
		return
	}
	rule, err := s.alertRules.Get(r.Context(), id)
	if err != nil {
		if errors.Is(err, rules.ErrNotFound) {
			writeErr(
				w,
				r,
				apierr.New(
					apierr.NotFound,
					"Rule not found",
					"Check the id against the alert rules list; the rule may have been deleted.",
				),
			)
			return
		}
		writeErr(w, r, internalErrMsg(r, err, "The alert rule could not be loaded"))
		return
	}
	apierr.WriteJSON(w, r, logger, http.StatusOK, encodeAlertRule(rule))
}

func (s *Server) createAlertRule(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	if !s.alertRules.Available() {
		writeErr(w, r, errDBNotOpen("Alert rules are unavailable: the database is not open"))
		return
	}
	in, err := decodeAlertRuleInput(r)
	if err != nil {
		writeErr(
			w,
			r,
			apierr.New(
				apierr.InvalidInput,
				"The alert rule is not valid: "+err.Error(),
				"Correct the rule and resend it.",
			),
		)
		return
	}
	if !s.ownGroup(w, r, in.GroupID) {
		return
	}
	rule, createErr := s.alertRules.Create(r.Context(), inputToRule(in))
	if createErr != nil {
		if ve, ok := errors.AsType[*rules.ValidationError](createErr); ok {
			writeErr(
				w,
				r,
				apierr.New(
					apierr.InvalidInput,
					"The alert rule is not valid: "+ve.Msg,
					"Correct the rule and resend it.",
				),
			)
			return
		}
		writeErr(w, r, internalErrMsg(r, createErr, "The alert rule could not be created"))
		return
	}
	w.Header().Set("Location", alertRulesPath+"/"+strconv.FormatInt(rule.ID, 10))
	apierr.WriteJSON(w, r, logger, http.StatusOK, encodeAlertRule(rule))
}

// replaceAlertRules makes the request's set the whole rule set. Every rule is
// checked before anything is written, and the write and its audit_log entry
// are one transaction, so a bad rule anywhere leaves the old set in force.
func (s *Server) replaceAlertRules(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	if !s.alertRules.Available() {
		writeErr(w, r, errDBNotOpen("Alert rules are unavailable: the database is not open"))
		return
	}
	set, err := decodeAlertRuleSet(r)
	if err != nil {
		writeErr(w, r, apierr.New(
			apierr.InvalidInput,
			"The alert rule set is not valid: "+err.Error(),
			"Correct the set and resend it; no rule was changed.",
		))
		return
	}
	for _, in := range set {
		if !s.ownGroup(w, r, in.GroupID) {
			return
		}
	}
	replaced, current, err := s.alertRules.ReplaceAll(r.Context(), set, rules.Actor{
		User: usernameFromContext(r), IP: s.proxies.ClientIP(r), UserAgent: r.UserAgent(),
	})
	if err != nil {
		if ve, ok := errors.AsType[*rules.ValidationError](err); ok {
			writeErr(w, r, apierr.New(
				apierr.InvalidInput,
				"The alert rule set is not valid: "+ve.Msg,
				"Correct the set and resend it; no rule was changed.",
			))
			return
		}
		writeErr(w, r, internalErrMsg(r, err, "The alert rules could not be replaced"))
		return
	}
	logger.InfoContext(r.Context(), "Alert rule set replaced",
		"event", "alert_rules.replace", "rules_before", replaced, "rules_after", len(current))
	apierr.WriteJSON(w, r, logger, http.StatusOK, AlertRuleListResponse{
		Count: len(current),
		Rules: encodeAlertRules(current),
	})
}

func (s *Server) updateAlertRule(w http.ResponseWriter, r *http.Request, id int64) {
	logger := logging.FromContext(r.Context())
	if !s.alertRules.Available() {
		writeErr(w, r, errDBNotOpen("Alert rules are unavailable: the database is not open"))
		return
	}
	in, err := decodeAlertRuleInput(r)
	if err != nil {
		writeErr(
			w,
			r,
			apierr.New(
				apierr.InvalidInput,
				"The alert rule is not valid: "+err.Error(),
				"Correct the rule and resend it.",
			),
		)
		return
	}
	if !s.ownGroup(w, r, in.GroupID) {
		return
	}
	// The use-case writes the row and echoes the freshly-read record so the
	// JSON reflects updated_at (falling back to the written shape on re-read).
	rule, updateErr := s.alertRules.Update(r.Context(), id, inputToRule(in))
	if updateErr != nil {
		if errors.Is(updateErr, rules.ErrNotFound) {
			writeErr(
				w,
				r,
				apierr.New(
					apierr.NotFound,
					"Rule not found",
					"Check the id against the alert rules list; the rule may have been deleted.",
				),
			)
			return
		}
		if ve, ok := errors.AsType[*rules.ValidationError](updateErr); ok {
			writeErr(
				w,
				r,
				apierr.New(
					apierr.InvalidInput,
					"The alert rule is not valid: "+ve.Msg,
					"Correct the rule and resend it.",
				),
			)
			return
		}
		writeErr(w, r, internalErrMsg(r, updateErr, "The alert rule could not be updated"))
		return
	}
	apierr.WriteJSON(w, r, logger, http.StatusOK, encodeAlertRule(rule))
}

func (s *Server) deleteAlertRule(w http.ResponseWriter, r *http.Request, id int64) {
	if !s.alertRules.Available() {
		writeErr(w, r, errDBNotOpen("Alert rules are unavailable: the database is not open"))
		return
	}
	if err := s.alertRules.Delete(r.Context(), id); err != nil {
		if errors.Is(err, rules.ErrNotFound) {
			writeErr(
				w,
				r,
				apierr.New(
					apierr.NotFound,
					"Rule not found",
					"Check the id against the alert rules list; the rule may have been deleted.",
				),
			)
			return
		}
		writeErr(w, r, internalErrMsg(r, err, "The alert rule could not be deleted"))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func decodeAlertRuleInput(r *http.Request) (*AlertRuleRequest, error) {
	if r.Body == nil {
		return nil, errors.New("body required")
	}
	var in AlertRuleRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return nil, errors.New("invalid JSON body: " + err.Error())
	}
	if err := checkAlertRuleInput(&in); err != nil {
		return nil, err
	}
	return &in, nil
}

// decodeAlertRuleSet reads a PUT /alert-rules body into use-case rules,
// checking each the way POST checks one. An empty list is a valid set; a
// missing one is not.
func decodeAlertRuleSet(r *http.Request) ([]rules.Rule, error) {
	if r.Body == nil {
		return nil, errors.New("body required")
	}
	var in AlertRuleSetRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return nil, errors.New("invalid JSON body: " + err.Error())
	}
	if in.Rules == nil {
		return nil, errors.New("'rules' required")
	}
	set := make([]rules.Rule, len(in.Rules))
	for i := range in.Rules {
		if err := checkAlertRuleInput(&in.Rules[i].AlertRuleRequest); err != nil {
			return nil, fmt.Errorf("rule %d: %w", i+1, err)
		}
		set[i] = inputToRule(&in.Rules[i].AlertRuleRequest)
	}
	return set, nil
}

// checkAlertRuleInput holds the fields every rule must carry.
func checkAlertRuleInput(in *AlertRuleRequest) error {
	if in.Name == "" {
		return errors.New("'name' required")
	}
	if in.AlertType == "" || in.AlertSeverity == "" || in.AlertTitle == "" {
		return errors.New("'alertType' + 'alertSeverity' + 'alertTitle' required")
	}
	return nil
}

// inputToRule maps the wire input to the use-case model. The ThresholdCount
// floor (>=1) is applied by the use-case, so it is passed through raw here.
func inputToRule(in *AlertRuleRequest) rules.Rule {
	return rules.Rule{
		Name:                 in.Name,
		Enabled:              in.Enabled,
		MatchKind:            in.MatchKind,
		MatchSeverity:        in.MatchSeverity,
		MatchPayloadContains: in.MatchPayloadContains,
		AlertType:            in.AlertType,
		AlertSeverity:        in.AlertSeverity,
		AlertTitle:           in.AlertTitle,
		AlertMessage:         in.AlertMessage,
		WindowSeconds:        in.WindowSeconds,
		ThresholdCount:       in.ThresholdCount,
		GroupID:              in.GroupID,
	}
}

func encodeAlertRule(rule rules.Rule) AlertRuleResponse {
	return AlertRuleResponse{
		ID:                   rule.ID,
		Name:                 rule.Name,
		Enabled:              rule.Enabled,
		MatchKind:            rule.MatchKind,
		MatchSeverity:        rule.MatchSeverity,
		MatchPayloadContains: rule.MatchPayloadContains,
		AlertType:            rule.AlertType,
		AlertSeverity:        rule.AlertSeverity,
		AlertTitle:           rule.AlertTitle,
		AlertMessage:         rule.AlertMessage,
		WindowSeconds:        rule.WindowSeconds,
		ThresholdCount:       rule.ThresholdCount,
		GroupID:              rule.GroupID,
		CreatedAt:            formatTime(rule.CreatedAt),
		UpdatedAt:            formatTime(rule.UpdatedAt),
	}
}

func encodeAlertRules(ruleList []rules.Rule) []AlertRuleResponse {
	out := make([]AlertRuleResponse, 0, len(ruleList))
	for _, r := range ruleList {
		out = append(out, encodeAlertRule(r))
	}
	return out
}
