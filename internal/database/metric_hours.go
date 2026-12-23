package database

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

// metricHour is what one series recorded in one hour.
type metricHour struct {
	clientID, targetID, metric string
	start                      time.Time
	samples                    int
	mean, peak                 float64
}

// metricHours selects hours: every series of a target kind, or of one target,
// for the metrics listed, over [from, to).
type metricHours struct {
	kind     string
	target   string // empty for every target
	metrics  []string
	from, to time.Time
}

// eachMetricHour visits the hours q selects, in no particular order. A whole
// hour comes from metrics_hourly when the retention engine has rolled it up:
// that is a fraction of the rows, and it outlives the raw samples. The rest,
// the partial hours at both ends included, are aggregated from the samples.
func eachMetricHour(ctx context.Context, db querier, q metricHours, visit func(metricHour)) error {
	from, to := q.from.UTC(), q.to.UTC()
	rolledUp, err := eachRolledUpHour(ctx, db, q, visit)
	if err != nil {
		return err
	}
	for hour := from.Truncate(time.Hour); hour.Before(to); hour = hour.Add(time.Hour) {
		if rolledUp[hour] {
			continue
		}
		if err = eachSampledHour(ctx, db, q, hour, from, to, visit); err != nil {
			return err
		}
	}
	return nil
}

// eachRolledUpHour visits the rolled-up hours wholly inside the window and
// returns which they were.
func eachRolledUpHour(
	ctx context.Context, db querier, q metricHours, visit func(metricHour),
) (map[time.Time]bool, error) {
	first := q.from.UTC().Truncate(time.Hour)
	if first.Before(q.from) {
		first = first.Add(time.Hour)
	}
	// The unary plus keeps those columns off their indexes. Without a target
	// they match most of the table, and the hours are few.
	where, args := `+target_kind = ?`, []any{q.kind}
	if q.target != "" {
		where, args = `target_kind = ? AND target_id = ?`, []any{q.kind, q.target}
	}
	in, inArgs := inList(q.metrics)
	args = append(append(args, first.Format(hourFormat), q.to.UTC().Truncate(time.Hour).Format(hourFormat)), inArgs...)
	rows, err := db.Query(ctx, `
		SELECT client_id, target_id, metric_type, hour_bucket, sample_count, avg_value, max_value
		FROM metrics_hourly
		WHERE `+where+` AND hour_bucket >= ? AND hour_bucket < ? AND +metric_type IN (`+in+`)
		  AND avg_value IS NOT NULL AND max_value IS NOT NULL`, args...)
	if err != nil {
		return nil, fmt.Errorf("query rolled-up hours: %w", err)
	}
	defer func() { _ = rows.Close() }()

	seen := make(map[time.Time]bool)
	var bucket string
	var hour metricHour
	for rows.Next() {
		previous := bucket
		if err = rows.Scan(&hour.clientID, &hour.targetID, &hour.metric, &bucket,
			&hour.samples, &hour.mean, &hour.peak); err != nil {
			return nil, fmt.Errorf("scan rolled-up hour: %w", err)
		}
		if bucket != previous {
			if hour.start, err = time.Parse(hourFormat, bucket); err != nil {
				return nil, fmt.Errorf("parse rolled-up hour %q: %w", bucket, err)
			}
			seen[hour.start] = true
		}
		visit(hour)
	}
	return seen, rows.Err()
}

// eachSampledHour aggregates the raw samples of one hour that lie in
// [from, to). It takes one hour at a time because SQLite then groups by series
// as it reads: grouping by hour as well would sort every sample first.
func eachSampledHour(
	ctx context.Context, db querier, q metricHours, start, from, to time.Time, visit func(metricHour),
) error {
	where, args := `s.target_kind = ?`, []any{q.kind}
	if q.target != "" {
		where, args = where+` AND s.target_id = ?`, append(args, q.target)
	}
	in, inArgs := inList(q.metrics)
	first, end := max(start.Unix(), from.Unix()), min(start.Add(time.Hour).Unix(), to.Unix())
	args = append(append(args, inArgs...), first, end)
	rows, err := db.Query(ctx, `
		SELECT s.client_id, s.target_id, s.metric_type, COUNT(*), AVG(m.value), MAX(m.value)
		`+seriesSamples+`
		WHERE `+where+` AND s.metric_type IN (`+in+`) AND m.ts >= ? AND m.ts < ?
		GROUP BY s.id`, args...)
	if err != nil {
		return fmt.Errorf("query sampled hour: %w", err)
	}
	defer func() { _ = rows.Close() }()
	hour := metricHour{start: start}
	for rows.Next() {
		if err = rows.Scan(&hour.clientID, &hour.targetID, &hour.metric,
			&hour.samples, &hour.mean, &hour.peak); err != nil {
			return fmt.Errorf("scan sampled hour: %w", err)
		}
		visit(hour)
	}
	return rows.Err()
}

// hoursBeforeSamples returns one target's rolled-up hours in the window from
// before its first remaining raw sample, oldest first. The samples of an
// install that upgraded to compact storage within the window start at the
// upgrade. firstSample is zero when there are none.
func (db *DB) hoursBeforeSamples(
	ctx context.Context, clientID string, q metricHours, firstSample time.Time,
) ([]metricHour, error) {
	if !firstSample.IsZero() {
		q.to = firstSample
	}
	var hours []metricHour
	_, err := eachRolledUpHour(ctx, db, q, func(h metricHour) {
		if h.clientID == clientID {
			hours = append(hours, h)
		}
	})
	slices.SortStableFunc(hours, func(a, b metricHour) int { return a.start.Compare(b.start) })
	return hours, err
}

// seriesSamples joins series to their samples. CROSS JOIN fixes the order:
// samples are clustered by series, so each series is one range read.
const seriesSamples = `FROM metric_series s CROSS JOIN metric_samples m ON m.series_id = s.id`

// inList returns the placeholders and arguments of an IN list.
func inList(values []string) (string, []any) {
	args := make([]any, len(values))
	for i, v := range values {
		args[i] = v
	}
	return strings.TrimSuffix(strings.Repeat("?, ", len(values)), ", "), args
}

// weightedMean is the mean over hours of the samples behind them.
type weightedMean struct {
	sum     float64
	samples int
}

func (m *weightedMean) add(h metricHour) {
	m.sum += h.mean * float64(h.samples)
	m.samples += h.samples
}

// value is the mean, or 0 with no samples.
func (m *weightedMean) value() float64 {
	return m.sum / float64(max(m.samples, 1))
}
