package database

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/flows"
)

// repository_flow_conversation.go reads one conversation's flows for the flow
// explorer's drilldown. Only flow_records keeps individual flows, so this
// reads the raw tier whatever the window; the caller resolves the window
// against the raw horizon.

// conversationFlowsWhere selects the conversation's flows in the window, in
// either direction. Its arguments are conversationArgs.
const conversationFlowsWhere = `
	FROM flow_records
	WHERE client_id = ? AND flow_end >= ? AND flow_end < ? AND protocol = ?
	  AND ((src_addr = ? AND dst_addr = ?) OR (src_addr = ? AND dst_addr = ?))`

func conversationArgs(q flows.ConversationQuery) []any {
	return []any{
		q.ClientID, q.From.UTC().Format(flowTimeFormat), q.To.UTC().Format(flowTimeFormat), q.Protocol,
		q.AddrA, q.AddrB, q.AddrB, q.AddrA,
	}
}

// ConversationFlows returns the traffic each way between q.AddrA and
// q.AddrB over q.Protocol in [q.From, q.To), and the q.Limit newest flows.
// A host talking to itself counts as A to B.
func (r *FlowRecordsRepository) ConversationFlows(
	ctx context.Context, q flows.ConversationQuery,
) (*flows.ConversationFlows, error) {
	args := conversationArgs(q)
	out := &flows.ConversationFlows{}

	totals, err := r.db.Query(ctx, `
		SELECT src_addr = ?, COUNT(*), CAST(TOTAL(bytes) AS INTEGER), CAST(TOTAL(packets) AS INTEGER)
		`+conversationFlowsWhere+`
		GROUP BY 1`, append([]any{q.AddrA}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("conversation totals: %w", err)
	}
	defer func() { _ = totals.Close() }()
	for totals.Next() {
		var aToB bool
		var d flows.Direction
		if scanErr := totals.Scan(&aToB, &d.Flows, &d.Bytes, &d.Packets); scanErr != nil {
			return nil, fmt.Errorf("scan conversation totals: %w", scanErr)
		}
		if aToB {
			out.AToB = d
		} else {
			out.BToA = d
		}
	}
	if err = totals.Err(); err != nil {
		return nil, fmt.Errorf("conversation totals: %w", err)
	}

	rows, err := r.db.Query(ctx, `
		SELECT id, flow_start, flow_end, src_addr, src_port, dst_addr, dst_port, tcp_flags,
		       bytes, packets, application, exporter
		`+conversationFlowsWhere+`
		ORDER BY flow_end DESC, id DESC
		LIMIT ?`, append(args, q.Limit)...)
	if err != nil {
		return nil, fmt.Errorf("conversation flows: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		f, scanErr := scanConversationFlow(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out.Flows = append(out.Flows, f)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("conversation flows: %w", err)
	}
	return out, nil
}

func scanConversationFlow(rows *sql.Rows) (flows.Flow, error) {
	var f flows.Flow
	var start, end string
	if err := rows.Scan(&f.ID, &start, &end, &f.SrcAddr, &f.SrcPort, &f.DstAddr, &f.DstPort,
		&f.TCPFlags, &f.Bytes, &f.Packets, &f.Application, &f.Exporter); err != nil {
		return flows.Flow{}, fmt.Errorf("scan conversation flow: %w", err)
	}
	var err error
	if f.Start, err = time.Parse(flowTimeFormat, start); err != nil {
		return flows.Flow{}, fmt.Errorf("conversation flow start: %w", err)
	}
	if f.End, err = time.Parse(flowTimeFormat, end); err != nil {
		return flows.Flow{}, fmt.Errorf("conversation flow end: %w", err)
	}
	return f, nil
}
