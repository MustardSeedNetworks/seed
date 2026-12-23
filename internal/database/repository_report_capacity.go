package database

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/reporting"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/forecast"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/ifrate"
)

// hourMiddle times an hour's mean at the middle of the hour it stands for.
const hourMiddle = 30 * time.Minute

// InterfaceUtilizationHistory returns each rated interface's hourly
// utilization in the window. Each hour's value is the busier direction's mean.
func (r *ReportMetricsRepository) InterfaceUtilizationHistory(
	ctx context.Context,
	window reporting.DateRange,
) ([]reporting.InterfaceUtilization, error) {
	busiest := make(map[ifKey]map[time.Time]float64)
	var keyErr error
	err := eachMetricHour(ctx, r.db, metricHours{
		kind:    ifrate.TargetKind,
		metrics: []string{ifrate.MetricInUtilization, ifrate.MetricOutUtilization},
		from:    window.Start, to: window.End,
	}, func(h metricHour) {
		k, parseErr := parseIfKey(h.clientID, h.targetID)
		if parseErr != nil {
			keyErr = parseErr
			return
		}
		if busiest[k] == nil {
			busiest[k] = make(map[time.Time]float64)
		}
		busiest[k][h.start] = max(busiest[k][h.start], h.mean)
	})
	if err = errors.Join(err, keyErr); err != nil {
		return nil, fmt.Errorf("querying interface utilization: %w", err)
	}
	if len(busiest) == 0 {
		return nil, nil
	}

	targets, err := r.targetNames(ctx)
	if err != nil {
		return nil, err
	}
	ifNames, err := r.interfaceNames(ctx)
	if err != nil {
		return nil, err
	}
	keys := slices.SortedFunc(maps.Keys(busiest), compareIfKeys)
	history := make([]reporting.InterfaceUtilization, 0, len(keys))
	for _, k := range keys {
		u := reporting.InterfaceUtilization{
			TargetID: k.target,
			Target:   cmp.Or(targets[k.target], k.target),
			IfIndex:  k.ifIndex,
			IfName:   ifNames[k],
		}
		for _, hour := range slices.SortedFunc(maps.Keys(busiest[k]), time.Time.Compare) {
			u.Hours = append(u.Hours, forecast.Point{At: hour.Add(hourMiddle), Value: busiest[k][hour]})
		}
		history = append(history, u)
	}
	return history, nil
}
