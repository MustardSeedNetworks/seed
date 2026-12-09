package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/flows"
	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/listener/flow"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/retention"
)

const flowConversationPath = "/api/v1/flows/conversation?"

func TestFlowConversationRejectsBadParameters(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ query, field string }{
		{"b=10.0.0.2&protocol=6", "a"},
		{"a=host&b=10.0.0.2&protocol=6", "a"},
		{"a=fe80::1%25en0&b=10.0.0.2&protocol=6", "a"},
		{"a=10.0.0.1&b=10.0.0.0/24&protocol=6", "b"},
		{"a=10.0.0.1&b=10.0.0.2", "protocol"},
		{"a=10.0.0.1&b=10.0.0.2&protocol=256", "protocol"},
		{"a=10.0.0.1&b=10.0.0.2&protocol=-1", "protocol"},
		{"a=10.0.0.1&b=10.0.0.2&protocol=6&limit=0", "limit"},
		{"a=10.0.0.1&b=10.0.0.2&protocol=6&limit=101", "limit"},
		{"a=10.0.0.1&b=10.0.0.2&protocol=6&range=yesterday", "range"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()
			s, _ := newHistoryServer(t)
			s.handleFlowConversation(rec, historyRequest(t, flowConversationPath+tc.query))
			require.Equal(t, http.StatusBadRequest, rec.Code)
			var body struct {
				Field string `json:"field"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
			require.Equal(t, tc.field, body.Field)
		})
	}
}

func TestFlowConversationRefusesARequestWithNoClientClaim(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	s, _ := newHistoryServer(t)
	s.handleFlowConversation(rec, httptest.NewRequest(http.MethodGet,
		flowConversationPath+"a=10.0.0.1&b=10.0.0.2&protocol=6", nil))
	require.Equal(t, http.StatusUnauthorized, rec.Code)
}

// The rollups hold conversation totals, not flows, so the drilldown never
// reaches past the raw horizon and says so when asked to.
func TestFlowConversationWindowIsTheRawHorizon(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC)
	pro := retention.HorizonsFor(license.TierPro)

	w := resolveFlowConversationWindow(now, 24*time.Hour, pro)
	require.Equal(t, historySourceRaw, w.Source)
	require.False(t, w.Clamped)

	w = resolveFlowConversationWindow(now, 90*24*time.Hour, pro)
	require.Equal(t, historySourceRaw, w.Source)
	require.True(t, w.Clamped)
	require.Equal(t, pro.RawDays, w.Days)
	require.Equal(t, 90, w.RequestedDays)
	require.Equal(t, now.AddDate(0, 0, -pro.RawDays), w.From)
}

func TestFlowConversationServesBothDirections(t *testing.T) {
	t.Parallel()

	s, db := newHistoryServer(t)
	end := time.Now().UTC().Add(-10 * time.Minute).Truncate(time.Millisecond)
	rec := func(src, dst string, srcPort, dstPort uint16, bytes, pkts uint64, ago time.Duration) flow.Record {
		return flow.Record{
			Exporter: netip.MustParseAddr("192.0.2.254"), Format: flow.FormatNetFlow9,
			Start: end.Add(-ago - time.Second), End: end.Add(-ago),
			SrcAddr: netip.MustParseAddr(src), DstAddr: netip.MustParseAddr(dst),
			SrcPort: srcPort, DstPort: dstPort, Protocol: 6, TCPFlags: 0x1b,
			Bytes: bytes, Packets: pkts,
		}
	}
	require.NoError(t, db.FlowRecords().InsertFlows(t.Context(), []flow.Record{
		rec("2001:db8::4", "10.0.0.1", 443, 50000, 9000, 6, 0),
		rec("10.0.0.1", "2001:db8::4", 50000, 443, 700, 5, time.Minute),
		rec("10.0.0.1", "2001:db8::4", 50001, 443, 300, 2, 2*time.Minute),
		rec("10.0.0.1", "10.0.0.2", 50002, 22, 50, 1, 0),
	}))

	// The ends in either order and in any spelling find the same pair.
	w := httptest.NewRecorder()
	s.handleFlowConversation(w, historyRequest(t,
		flowConversationPath+"a=2001:0DB8:0:0::4&b=10.0.0.1&protocol=6&limit=2"))
	require.Equal(t, http.StatusOK, w.Code)
	var got FlowConversationResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))

	require.Equal(t, "10.0.0.1", got.AddrA, "ordered as top-conversations orders a pair")
	require.Equal(t, "2001:db8::4", got.AddrB)
	require.Equal(t, 6, got.Protocol)
	require.Equal(t, historySourceRaw, got.Window.Source)
	require.Equal(t, flows.Direction{Flows: 2, Bytes: 1000, Packets: 7}, got.AToB)
	require.Equal(t, flows.Direction{Flows: 1, Bytes: 9000, Packets: 6}, got.BToA)
	require.Equal(t, []flows.Flow{
		{
			ID:    1,
			Start: end.Add(-time.Second), End: end,
			SrcAddr: "2001:db8::4", SrcPort: 443, DstAddr: "10.0.0.1", DstPort: 50000,
			TCPFlags: 0x1b, Bytes: 9000, Packets: 6, Application: "https", Exporter: "192.0.2.254",
		},
		{
			ID:    2,
			Start: end.Add(-time.Minute - time.Second), End: end.Add(-time.Minute),
			SrcAddr: "10.0.0.1", SrcPort: 50000, DstAddr: "2001:db8::4", DstPort: 443,
			TCPFlags: 0x1b, Bytes: 700, Packets: 5, Application: "https", Exporter: "192.0.2.254",
		},
	}, got.Flows, "newest first, cut at the limit; the totals still count all three")

	w = httptest.NewRecorder()
	s.handleFlowConversation(w, historyRequest(t,
		flowConversationPath+"a=10.0.0.1&b=10.0.0.2&protocol=17"))
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"flows":[]`)
}
