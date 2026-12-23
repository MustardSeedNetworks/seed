package database

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/timeseries/ifrate"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/ifstats"
	"github.com/MustardSeedNetworks/seed/internal/topology"
)

// InterfaceStats lists every interface a polling target of clientID has
// reported, joined to the points of its most recent rated poll. The latest
// poll is found by its error rate, which RecordInterfaceRates stores on every
// rated poll; octets and utilization may be absent from it.
func (r *MetricsRepository) InterfaceStats(ctx context.Context, clientID string) ([]ifstats.Interface, error) {
	rows, err := r.db.Query(ctx, `
		WITH ifs AS (
			SELECT pt.id AS target_id, pt.name AS target_name, ti.if_index,
			       COALESCE(NULLIF(ti.if_name, ''), ti.if_descr, '') AS name,
			       COALESCE(ti.if_alias, '') AS alias,
			       COALESCE(ti.if_oper_status, 0) AS oper,
			       COALESCE(ti.speed_bps, 0) AS speed,
			       pt.id || '/' || ti.if_index AS rate_key
			FROM polling_targets pt
			JOIN topology_target_nodes ttn ON ttn.client_id = pt.client_id AND ttn.target_id = pt.id
			JOIN topology_interfaces ti ON ti.node_id = ttn.node_id
			WHERE pt.client_id = ?
		), latest AS (
			SELECT ifs.target_id, ifs.target_name, ifs.if_index, ifs.name, ifs.alias, ifs.oper, ifs.speed, ifs.rate_key,
			       (SELECT MAX(ts) FROM metric_samples WHERE series_id = e.id) AS sampled_at
			FROM ifs
			LEFT JOIN metric_series e ON e.target_id = ifs.rate_key AND e.metric_type = ?
			  AND e.target_kind = ? AND e.client_id = ?
		)
		SELECT l.target_id, l.target_name, l.if_index, l.name, l.alias, l.oper, l.speed,
		       l.sampled_at, s.metric_type, m.value
		FROM latest l
		LEFT JOIN metric_series s ON s.target_id = l.rate_key AND s.target_kind = ? AND s.client_id = ?
		LEFT JOIN metric_samples m ON m.series_id = s.id AND m.ts = l.sampled_at
		ORDER BY l.target_id, l.if_index
	`, clientID, ifrate.MetricInErrors, ifrate.TargetKind, clientID, ifrate.TargetKind, clientID)
	if err != nil {
		return nil, fmt.Errorf("query interface stats: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []ifstats.Interface
	for rows.Next() {
		var (
			iface     ifstats.Interface
			oper      int
			sampledAt sql.NullInt64
			metric    sql.NullString
			value     sql.NullFloat64
		)
		if scanErr := rows.Scan(&iface.TargetID, &iface.TargetName, &iface.IfIndex, &iface.Name,
			&iface.Alias, &oper, &iface.SpeedBps, &sampledAt, &metric, &value); scanErr != nil {
			return nil, fmt.Errorf("scan interface stats: %w", scanErr)
		}
		// Rows arrive grouped by interface, one per series; value is null for
		// a series the latest poll did not store.
		if n := len(out); n == 0 || out[n-1].TargetID != iface.TargetID || out[n-1].IfIndex != iface.IfIndex {
			iface.OperStatus = ifstats.OperStatusFromMIB(oper)
			if sampledAt.Valid {
				iface.Rates = &ifstats.Rates{At: time.Unix(sampledAt.Int64, 0).UTC()}
			}
			out = append(out, iface)
		}
		if rates := out[len(out)-1].Rates; rates != nil && value.Valid {
			setRate(rates, metric.String, value.Float64)
		}
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("interface stats rows: %w", rowsErr)
	}
	return out, nil
}

// PortUtilization lists every interface of every node a polling target of
// clientID resolves to, with the larger direction of the utilization stored
// for its most recent rated poll; nil when that poll could not rate the
// octets or there is none yet. The latest poll is found as InterfaceStats
// finds it.
func (r *MetricsRepository) PortUtilization(ctx context.Context, clientID string) ([]topology.PortUtilization, error) {
	rows, err := r.db.Query(ctx, `
		WITH ports AS (
			SELECT ttn.node_id, ti.if_index,
			       COALESCE(ti.if_name, '') AS if_name, COALESCE(ti.if_descr, '') AS if_descr,
			       pt.id || '/' || ti.if_index AS rate_key
			FROM polling_targets pt
			JOIN topology_target_nodes ttn ON ttn.client_id = pt.client_id AND ttn.target_id = pt.id
			JOIN topology_interfaces ti ON ti.node_id = ttn.node_id
			WHERE pt.client_id = ?
		), latest AS (
			SELECT ports.node_id, ports.if_index, ports.if_name, ports.if_descr, ports.rate_key,
			       (SELECT MAX(ts) FROM metric_samples WHERE series_id = e.id) AS sampled_at
			FROM ports
			LEFT JOIN metric_series e ON e.target_id = ports.rate_key AND e.metric_type = ?
			  AND e.target_kind = ? AND e.client_id = ?
		)
		SELECT l.node_id, l.if_index, l.if_name, l.if_descr, MAX(m.value)
		FROM latest l
		LEFT JOIN metric_series s ON s.target_id = l.rate_key AND s.target_kind = ? AND s.client_id = ?
		  AND s.metric_type IN (?, ?)
		LEFT JOIN metric_samples m ON m.series_id = s.id AND m.ts = l.sampled_at
		GROUP BY l.rate_key, l.node_id, l.if_index, l.if_name, l.if_descr
	`, clientID, ifrate.MetricInErrors, ifrate.TargetKind, clientID,
		ifrate.TargetKind, clientID, ifrate.MetricInUtilization, ifrate.MetricOutUtilization)
	if err != nil {
		return nil, fmt.Errorf("query port utilization: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []topology.PortUtilization
	for rows.Next() {
		var (
			port topology.PortUtilization
			pct  sql.NullFloat64
		)
		if scanErr := rows.Scan(&port.NodeID, &port.IfIndex, &port.IfName, &port.IfDescr, &pct); scanErr != nil {
			return nil, fmt.Errorf("scan port utilization: %w", scanErr)
		}
		if pct.Valid {
			port.Pct = &pct.Float64
		}
		out = append(out, port)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("port utilization rows: %w", rowsErr)
	}
	return out, nil
}

// setRate files one stored point under its field. Points the list does not
// show (the EtherLike-MIB rates) are left out.
func setRate(r *ifstats.Rates, metric string, v float64) {
	switch metric {
	case ifrate.MetricInOctets:
		r.InOctets = &v
	case ifrate.MetricOutOctets:
		r.OutOctets = &v
	case ifrate.MetricInUtilization:
		r.InUtilization = &v
	case ifrate.MetricOutUtilization:
		r.OutUtilization = &v
	case ifrate.MetricInErrors:
		r.InErrors = v
	case ifrate.MetricOutErrors:
		r.OutErrors = v
	case ifrate.MetricInDiscards:
		r.InDiscards = v
	case ifrate.MetricOutDiscards:
		r.OutDiscards = v
	}
}

// chartedRates are the points setRate files.
func chartedRates() []string {
	return []string{
		ifrate.MetricInOctets, ifrate.MetricOutOctets, ifrate.MetricInUtilization, ifrate.MetricOutUtilization,
		ifrate.MetricInErrors, ifrate.MetricOutErrors, ifrate.MetricInDiscards, ifrate.MetricOutDiscards,
	}
}

// InterfaceRates reads the rated polls RecordInterfaceRates stored for one
// interface of clientID in (from, to], oldest first. Hours whose polls are
// gone but were rolled up come first, one entry an hour: the mean of octets
// and utilization, the peak of errors and discards.
func (r *MetricsRepository) InterfaceRates(
	ctx context.Context, clientID, targetID string, ifIndex uint32, from, to time.Time,
) ([]ifstats.Rates, error) {
	key := rateKey(targetID, ifIndex)
	polls, err := samplesByTime(ctx, r.db, clientID, ifrate.TargetKind, key, from, to,
		func(at time.Time) ifstats.Rates { return ifstats.Rates{At: at} }, setRate)
	if err != nil {
		return nil, fmt.Errorf("query interface rates: %w", err)
	}
	var first time.Time
	if len(polls) > 0 {
		first = polls[0].At
	}
	hours, err := r.db.hoursBeforeSamples(ctx, clientID, metricHours{
		kind: ifrate.TargetKind, target: key, metrics: chartedRates(), from: from, to: to,
	}, first)
	if err != nil {
		return nil, fmt.Errorf("query interface rates: %w", err)
	}
	var rolledUp []ifstats.Rates
	for _, h := range hours {
		at := h.start.Add(hourMiddle)
		if n := len(rolledUp); n == 0 || !rolledUp[n-1].At.Equal(at) {
			rolledUp = append(rolledUp, ifstats.Rates{At: at})
		}
		value := h.mean
		switch h.metric {
		case ifrate.MetricInErrors, ifrate.MetricOutErrors, ifrate.MetricInDiscards, ifrate.MetricOutDiscards:
			value = h.peak
		}
		setRate(&rolledUp[len(rolledUp)-1], h.metric, value)
	}
	return append(rolledUp, polls...), nil
}

// samplesByTime reads one target's samples in (from, to], oldest first, and
// gathers the points taken at the same time into one T.
func samplesByTime[T any](
	ctx context.Context, db *DB, clientID, kind, targetID string, from, to time.Time,
	start func(at time.Time) T, set func(entry *T, metric string, value float64),
) ([]T, error) {
	rows, err := db.Query(ctx, `
		SELECT m.ts, s.metric_type, m.value
		`+seriesSamples+`
		WHERE s.target_id = ? AND s.client_id = ? AND s.target_kind = ? AND m.ts > ? AND m.ts <= ?
		ORDER BY m.ts
	`, targetID, clientID, kind, from.Unix(), to.Unix())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []T
	var last int64
	for rows.Next() {
		var ts int64
		var metric string
		var value float64
		if err = rows.Scan(&ts, &metric, &value); err != nil {
			return nil, err
		}
		if len(out) == 0 || ts != last {
			out = append(out, start(time.Unix(ts, 0).UTC()))
			last = ts
		}
		set(&out[len(out)-1], metric, value)
	}
	return out, rows.Err()
}

// rateKey is the target_id RecordInterfaceRates keys an interface's points by.
func rateKey(targetID string, ifIndex uint32) string {
	return targetID + "/" + strconv.FormatUint(uint64(ifIndex), 10)
}
