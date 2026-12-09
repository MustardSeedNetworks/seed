package database_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/flows"
)

// The conversation read is worked from seedTopFixture: A and B exchange two
// TCP flows (1000 B / 10 pkts A to B at 10:05, 500 B / 5 pkts B to A at
// 10:10) and one UDP flow, which is a different conversation.
func TestFlowConversationFlows(t *testing.T) {
	db, cleanup := testDB(t)
	defer cleanup()
	from, to := seedTopFixture(t, db)
	ctx := context.Background()
	at := func(h, m int) time.Time {
		return flowDay().Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
	}
	read := func(t *testing.T, q flows.ConversationQuery) *flows.ConversationFlows {
		t.Helper()
		got, err := db.FlowRecords().ConversationFlows(ctx, q)
		require.NoError(t, err)
		return got
	}
	query := func(a, b string, proto int) flows.ConversationQuery {
		return flows.ConversationQuery{
			ClientID: "default", AddrA: a, AddrB: b, Protocol: proto, From: from, To: to, Limit: 10,
		}
	}

	t.Run("both directions, newest first", func(t *testing.T) {
		got := read(t, query(hostA, hostB, 6))
		require.Equal(t, flows.Direction{Flows: 1, Bytes: 1000, Packets: 10}, got.AToB)
		require.Equal(t, flows.Direction{Flows: 1, Bytes: 500, Packets: 5}, got.BToA)
		require.Len(t, got.Flows, 2)
		require.Equal(t, flows.Flow{
			ID:    2,
			Start: at(10, 10).Add(-time.Second), End: at(10, 10),
			SrcAddr: hostB, DstAddr: hostA, Bytes: 500, Packets: 5,
			Application: "unknown", Exporter: "192.0.2.254",
		}, got.Flows[0])
		require.Equal(t, hostA, got.Flows[1].SrcAddr)
	})

	t.Run("the flows add up to the top-conversations row", func(t *testing.T) {
		top, err := db.FlowRecords().TopConversations(ctx, flows.Query{
			ClientID: "default", Tier: flows.TierRaw, From: from, To: to, By: flows.RankBytes, Limit: 10,
		})
		require.NoError(t, err)
		got := read(t, query(hostA, hostB, 6))
		var bytes, packets int64
		for _, f := range got.Flows {
			bytes += f.Bytes
			packets += f.Packets
		}
		require.Contains(t, top, flows.Conversation{
			AddrA: hostA, AddrB: hostB, Protocol: 6, Bytes: bytes, Packets: packets,
		})
	})

	t.Run("the pair is read either way round", func(t *testing.T) {
		got := read(t, query(hostB, hostA, 6))
		require.Equal(t, flows.Direction{Flows: 1, Bytes: 500, Packets: 5}, got.AToB)
		require.Equal(t, flows.Direction{Flows: 1, Bytes: 1000, Packets: 10}, got.BToA)
	})

	t.Run("the limit trims the list, not the totals", func(t *testing.T) {
		q := query(hostA, hostB, 6)
		q.Limit = 1
		got := read(t, q)
		require.Len(t, got.Flows, 1)
		require.Equal(t, hostB, got.Flows[0].SrcAddr, "the newest flow is kept")
		require.Equal(t, int64(1), got.AToB.Flows)
		require.Equal(t, int64(1), got.BToA.Flows)
	})

	t.Run("another protocol is another conversation", func(t *testing.T) {
		got := read(t, query(hostA, hostB, 17))
		require.Equal(t, flows.Direction{Flows: 1, Bytes: 40, Packets: 1}, got.AToB)
		require.Equal(t, flows.Direction{}, got.BToA)
	})

	t.Run("a host talking to itself counts once, as A to B", func(t *testing.T) {
		got := read(t, query(hostD, hostD, 1))
		require.Equal(t, flows.Direction{Flows: 1, Bytes: 100, Packets: 1}, got.AToB)
		require.Equal(t, flows.Direction{}, got.BToA)
		require.Len(t, got.Flows, 1)
	})

	t.Run("outside the window and other tenants read nothing", func(t *testing.T) {
		q := query(hostA, hostB, 6)
		q.From, q.To = to, to.Add(time.Hour)
		require.Equal(t, &flows.ConversationFlows{}, read(t, q))

		q = query(hostA, hostB, 6)
		q.ClientID = "other"
		require.Equal(t, &flows.ConversationFlows{}, read(t, q))
	})
}
