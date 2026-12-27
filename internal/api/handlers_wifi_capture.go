package api

// handlers_wifi_capture.go turns the monitor-mode Wi-Fi capture on and off
// (D-SEED-307, ADR 0012). A capture takes a Wi-Fi card off its network, so Start
// takes the caller's password (ADR 0036) and is refused when the request itself
// came over that card, or may have.

import (
	"cmp"
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"slices"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/logsafe"

	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/wifi"
	wificapture "github.com/MustardSeedNetworks/seed/internal/wifi/capture"
	"github.com/MustardSeedNetworks/seed/internal/wifi/radio"
)

const (
	// maxWiFiCaptureBodySize caps a Start body: one interface name.
	maxWiFiCaptureBodySize = 4 << 10
)

// WiFiCaptureStartRequest is the body of POST /api/v1/wifi/capture/start.
type WiFiCaptureStartRequest struct {
	Card string `json:"card"`
}

// WiFiCaptureResponse is the monitor-mode capture: what it is doing, why it is
// off when it should be on, and the cards it can use.
type WiFiCaptureResponse struct {
	// Supported is false where Seed cannot take a Wi-Fi card at all.
	Supported bool   `json:"supported"`
	State     string `json:"state"     jsonschema:"enum=off,enum=waiting,enum=on"`
	// Card is the one capturing, or the one Problem is about.
	Card    string `json:"card,omitempty"`
	Problem string `json:"problem,omitempty" jsonschema:"enum=uplink,enum=no_route,enum=not_approved,enum=unlicensed,enum=gave_up,enum=switched_on,enum=radio_busy,enum=connected,enum=removed,enum=not_given_back"`
	// RestoreCommand puts a card back on its network by hand.
	RestoreCommand string            `json:"restoreCommand"`
	Cards          []WiFiCaptureCard `json:"cards"`
}

// WiFiCaptureCard is one Wi-Fi card of this host.
type WiFiCaptureCard struct {
	Name string `json:"name"`
	// Network is the one the card is on, given with a Refusal.
	Network string `json:"network,omitempty"`
	// Refusal is why Start would be refused for this request.
	Refusal string `json:"refusal,omitempty" jsonschema:"enum=not_approved,enum=own_connection,enum=unknown_connection,enum=connected"`
}

// The refusals of a card besides a missing approval.
const (
	refusalNotApproved       = "not_approved"
	refusalOwnConnection     = "own_connection"
	refusalUnknownConnection = "unknown_connection"
	refusalConnected         = "connected"
)

// wifiCards is what the capture's routes ask this host.
type wifiCards interface {
	Cards(ctx context.Context) ([]string, error)
	Network(card string) string
	RequestPath(card string, local, peer netip.Addr) radio.Path
	OtherWayOut(card string) bool
	// Connected reports whether card is on a network or joining one.
	Connected(ctx context.Context, card string) bool
}

type hostWiFiCards struct{ radio.Radio }

func (hostWiFiCards) Network(card string) string {
	info := wifi.NewManager(card).GetInfo()
	if info == nil {
		return "" // on no network, as during a capture
	}
	return info.SSID
}

func (hostWiFiCards) RequestPath(card string, local, peer netip.Addr) radio.Path {
	return radio.RequestPath(card, local, peer)
}

func (hostWiFiCards) OtherWayOut(card string) bool { return radio.OtherWayOut(card) }

func (s *Server) wifiCapture() *wificapture.Controller {
	if s.background == nil {
		return nil
	}
	return s.background.WiFiCapture
}

func (s *Server) handleWiFiCapture(w http.ResponseWriter, r *http.Request) {
	s.writeWiFiCapture(w, r)
}

func (s *Server) writeWiFiCapture(w http.ResponseWriter, r *http.Request) {
	resp := WiFiCaptureResponse{
		State: string(wificapture.StateOff), RestoreCommand: radio.RestoreCommand, Cards: []WiFiCaptureCard{},
	}
	if capture := s.wifiCapture(); capture != nil {
		now := capture.Status()
		resp.Supported = true
		resp.State, resp.Card, resp.Problem = string(now.State), now.Card, string(now.Problem)
		resp.RestoreCommand = cmp.Or(now.Command, radio.RestoreCommand)
		names, err := s.wifiCards.Cards(r.Context())
		if err != nil {
			logging.FromContext(r.Context()).WarnContext(r.Context(), "the Wi-Fi cards cannot be listed", "error", err)
		}
		for _, name := range names {
			card := WiFiCaptureCard{Name: name, Refusal: s.wifiCardRefusal(r, name)}
			if card.Refusal != "" { // one that can be used is on no network
				card.Network = s.wifiCards.Network(name)
			}
			resp.Cards = append(resp.Cards, card)
		}
	}
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, resp)
}

// wifiCardRefusal is why this request may not start a capture on card, or "".
func (s *Server) wifiCardRefusal(r *http.Request, card string) string {
	if approved, err := s.interfaces.IsApproved(card); err != nil || !approved {
		return refusalNotApproved
	}
	local, peer := connectionEnds(r)
	switch s.wifiCards.RequestPath(card, local, peer) {
	case radio.PathCard:
		return refusalOwnConnection
	case radio.PathUnknown:
		if !s.wifiCards.OtherWayOut(card) {
			return refusalUnknownConnection
		}
	case radio.PathElsewhere:
	}
	if s.wifiCards.Connected(r.Context(), card) {
		return refusalConnected
	}
	return ""
}

// connectionEnds are the addresses of the connection itself, never those a
// header claims. An address that cannot be read is the zero one.
func connectionEnds(r *http.Request) (netip.Addr, netip.Addr) {
	var local netip.Addr
	if addr, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr); ok {
		if ap, err := netip.ParseAddrPort(addr.String()); err == nil {
			local = ap.Addr()
		}
	}
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return local, netip.Addr{}
	}
	return local, peer.Addr()
}

func (s *Server) handleWiFiCaptureStart(w http.ResponseWriter, r *http.Request) {
	// Once begun, a change is carried through and audited even if the client goes.
	r = r.WithContext(context.WithoutCancel(r.Context()))
	var req WiFiCaptureStartRequest
	if !decodeJSONStrict(w, r, &req, maxWiFiCaptureBodySize) {
		return
	}
	capture := s.wifiCapture()
	if capture == nil {
		writeErr(w, r, errWiFiCaptureUnsupported(r))
		return
	}
	cards, err := s.wifiCards.Cards(r.Context())
	i := slices.Index(cards, req.Card)
	if err != nil || i < 0 {
		writeErr(w, r, localErr(r, apierr.InterfaceNotFound, "errors.wifiCapture.noCard",
			"errors.wifiCapture.noCardHint").WithField("card"))
		return
	}
	// From here on the name is the host's own, not the request's.
	card := cards[i]
	if !s.requireApprovedInterface(w, r, card, actionWiFi) {
		return
	}
	data := map[string]any{"card": card}
	loc := i18n.FromRequest(r)
	switch s.wifiCardRefusal(r, card) {
	case refusalOwnConnection:
		writeErr(w, r, apierr.New(apierr.Precondition,
			loc.TWithData("errors.wifiCapture.ownConnection", data), loc.T("errors.wifiCapture.cableHint")))
		return
	case refusalUnknownConnection:
		writeErr(w, r, apierr.New(apierr.Precondition,
			loc.TWithData("errors.wifiCapture.unknownConnection", data), loc.T("errors.wifiCapture.cableHint")))
		return
	case refusalConnected:
		writeErr(w, r, wifiCaptureErr(r, card, "", wificapture.ErrConnected, "failed"))
		return
	}
	if !s.redeemStepUp(w, r) {
		return
	}

	before := capture.Status()
	network := s.wifiCards.Network(card)
	if err = capture.Start(r.Context(), card); err != nil {
		if !errors.Is(err, wificapture.ErrCutOff) {
			network = "" // refused before anything changed
		}
		s.auditWiFiCapture(r, "wifi.capture.start_failed", card, network, before, capture.Status(), err)
		writeErr(w, r, wifiCaptureErr(r, card, capture.Status().Command, err, "failed"))
		return
	}
	s.auditWiFiCapture(r, "wifi.capture.started", card, network, before, capture.Status(), nil)
	s.writeWiFiCapture(w, r)
}

func (s *Server) handleWiFiCaptureStop(w http.ResponseWriter, r *http.Request) {
	r = r.WithContext(context.WithoutCancel(r.Context()))
	capture := s.wifiCapture()
	if capture == nil {
		writeErr(w, r, errWiFiCaptureUnsupported(r))
		return
	}
	before := capture.Status()
	if err := capture.Stop(r.Context()); err != nil {
		action := "wifi.capture.stop_failed"
		if errors.Is(err, wificapture.ErrNotSaved) && !errors.Is(err, wificapture.ErrNotGivenBack) {
			action = "wifi.capture.stopped" // it did stop
		}
		s.auditWiFiCapture(r, action, before.Card, "", before, capture.Status(), err)
		writeErr(w, r, wifiCaptureErr(r, before.Card, capture.Status().Command, err, "stopFailed"))
		return
	}
	if before.State != wificapture.StateOff || before.Problem == wificapture.ProblemNotGivenBack {
		s.auditWiFiCapture(r, "wifi.capture.stopped", before.Card, "", before, capture.Status(), nil)
	}
	s.writeWiFiCapture(w, r)
}

func (s *Server) auditWiFiCapture(
	r *http.Request, action, card, network string, before, after wificapture.Status, failure error,
) {
	view := func(st wificapture.Status) map[string]any {
		v := map[string]any{"state": string(st.State)}
		if st.Problem != wificapture.ProblemNone {
			v["problem"] = string(st.Problem)
		}
		return v
	}
	now := view(after)
	if network != "" {
		now["disconnectedFrom"] = network
	}
	if failure != nil {
		now["error"] = failure.Error()
	}
	s.recordAudit(r, action, auditResourceWiFiCapture, card, view(before), now)
	logging.FromContext(r.Context()).InfoContext(r.Context(), "Wi-Fi capture changed",
		"event", action, "user", usernameFromContext(r), "interface", logsafe.String(card),
		"client_ip", s.proxies.ClientIP(r))
}

func errWiFiCaptureUnsupported(r *http.Request) *apierr.Error {
	return localErr(r, apierr.Precondition, "errors.wifiCapture.unsupported", "errors.wifiCapture.unsupportedHint")
}

// wifiCaptureErr says what to do about a capture that did not start or stop.
// command gives back a card that is still off its network, and otherwise is the
// text for an error that has none of its own.
func wifiCaptureErr(r *http.Request, card, command string, err error, otherwise string) *apierr.Error {
	loc := i18n.FromRequest(r)
	if errors.Is(err, radio.ErrDown) {
		command = radio.UpCommand(card)
	}
	data := map[string]any{
		"card": card, "monitor": radio.MonitorName, "command": cmp.Or(command, radio.RestoreCommand),
	}
	say := func(code apierr.Code, key string) *apierr.Error {
		key = "errors.wifiCapture." + key
		return apierr.Wrap(err, code, loc.TWithData(key, data), loc.TWithData(key+"Hint", data))
	}
	switch {
	case errors.Is(err, wificapture.ErrAlreadyOn):
		return say(apierr.Conflict, "alreadyOn")
	case errors.Is(err, wificapture.ErrNotGivenBack):
		return say(apierr.Internal, "notGivenBack")
	case errors.Is(err, wificapture.ErrNotSaved) && otherwise == "stopFailed":
		return say(apierr.Internal, "notSaved")
	case errors.Is(err, wificapture.ErrConnected):
		return say(apierr.Precondition, "connected")
	case errors.Is(err, wificapture.ErrReleased):
		return say(apierr.Precondition, "released")
	case errors.Is(err, wificapture.ErrTooSlow):
		return say(apierr.Internal, "tooSlow")
	case errors.Is(err, radio.ErrNotOurs):
		return say(apierr.Conflict, "notOurs")
	case errors.Is(err, radio.ErrInUse):
		return say(apierr.Conflict, "inUse")
	case errors.Is(err, radio.ErrInGroup):
		return say(apierr.Precondition, "inGroup")
	case errors.Is(err, radio.ErrDown):
		return say(apierr.Precondition, "down")
	case errors.Is(err, radio.ErrSwitchedOff):
		return say(apierr.Precondition, "switchedOff")
	case errors.Is(err, radio.ErrUnmanaged):
		return say(apierr.Precondition, "unmanaged")
	case errors.Is(err, radio.ErrNoAnswer):
		return say(apierr.Precondition, "noAnswer")
	case errors.Is(err, radio.ErrOnlyWayOut):
		return apierr.Wrap(err, apierr.Precondition,
			loc.TWithData("errors.wifiCapture.onlyWayOut", data), loc.T("errors.wifiCapture.cableHint"))
	}
	return say(apierr.Internal, otherwise)
}
