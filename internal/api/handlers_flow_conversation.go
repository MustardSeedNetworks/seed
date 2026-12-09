package api

import (
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/flows"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/retention"
)

// handlers_flow_conversation.go serves the flow explorer's drilldown: one
// conversation's flows. Individual flows are kept only in flow_records, so
// the window resolves against the raw horizon whatever was asked for, and the
// response's window says how much of the request that covers.

// FlowConversationResponse is one conversation over the window: the traffic
// each way and the newest flows. AddrA and AddrB are ordered as the
// top-conversations list orders them; AToB is traffic from AddrA to AddrB.
type FlowConversationResponse struct {
	Window   HistoryWindowResponse `json:"window"`
	AddrA    string                `json:"addrA"`
	AddrB    string                `json:"addrB"`
	Protocol int                   `json:"protocol"`
	AToB     flows.Direction       `json:"aToB"`
	BToA     flows.Direction       `json:"bToA"`
	Flows    []flows.Flow          `json:"flows"`
}

// handleFlowConversation serves GET /api/v1/flows/conversation.
func (s *Server) handleFlowConversation(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query()
	a, okA := flowConversationAddr(w, r, "a")
	if !okA {
		return
	}
	b, okB := flowConversationAddr(w, r, "b")
	if !okB {
		return
	}
	addrA, addrB := min(a, b), max(a, b)

	protocol, err := strconv.Atoi(params.Get("protocol"))
	if err != nil || protocol < 0 || protocol > math.MaxUint8 {
		writeErr(w, r, localErr(r, apierr.InvalidInput,
			"errors.flows.invalidProtocol", "errors.flows.invalidProtocolHint").WithField("protocol"))
		return
	}
	limit, ok := flowLimit(w, r)
	if !ok {
		return
	}
	clientID, ok := s.callerClient(w, r)
	if !ok {
		return
	}
	window, ok := s.historyWindow(w, r, resolveFlowConversationWindow)
	if !ok {
		return
	}

	got, err := s.flows.ConversationFlows(r.Context(), flows.ConversationQuery{
		ClientID: clientID,
		AddrA:    addrA,
		AddrB:    addrB,
		Protocol: protocol,
		From:     window.From,
		To:       window.To,
		Limit:    limit,
	})
	if err != nil {
		flowReadFailed(w, r, err)
		return
	}
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, FlowConversationResponse{
		Window:   windowResponse(window),
		AddrA:    addrA,
		AddrB:    addrB,
		Protocol: protocol,
		AToB:     got.AToB,
		BToA:     got.BToA,
		Flows:    emptyIfNil(got.Flows),
	})
}

// flowConversationAddr parses one end of the conversation into the form the
// collector stores, so any valid spelling of an address finds its flows.
func flowConversationAddr(w http.ResponseWriter, r *http.Request, field string) (string, bool) {
	addr, err := netip.ParseAddr(r.URL.Query().Get(field))
	if err != nil || addr.Zone() != "" {
		writeErr(w, r, localErr(r, apierr.InvalidInput,
			"errors.flows.invalidAddress", "errors.flows.invalidAddressHint").WithField(field))
		return "", false
	}
	return addr.String(), true
}

// resolveFlowConversationWindow is resolveHistoryWindow over the raw horizon
// alone: the rollups keep conversation totals, not flows, so a window past
// the raw horizon is served clamped to it.
func resolveFlowConversationWindow(now time.Time, requested time.Duration, h retention.TierHorizons) historyWindow {
	h.HourlyDays, h.DailyDays = 0, 0
	return resolveHistoryWindow(now, requested, h)
}
