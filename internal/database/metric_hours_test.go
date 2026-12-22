package database_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/reporting"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/ifrate"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/sla"
)

// metricStart is a whole hour.
func metricStart() time.Time { return time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC) }

// recordRates stores a poll every ten minutes for four hours, on two
// interfaces, with values that differ from poll to poll.
func recordRates(t *testing.T, db *database.DB) {
	t.Helper()
	var rates []ifrate.Rate
	for i := range 24 {
		for port := range uint32(2) {
			v := float64(i*i%17) + float64(port)
			rates = append(rates, ifrate.Rate{
				ClientID: database.DefaultClientID, TargetID: "sw", IfIndex: port + 1,
				At: metricStart().Add(time.Duration(i) * 10 * time.Minute),
				Octets: &ifrate.Octets{
					In: v * 1000, Out: v, Utilization: &ifrate.Utilization{In: v, Out: v / 2},
				},
				InErrors: v / 10,
			})
		}
	}
	require.NoError(t, db.Metrics().RecordInterfaceRates(t.Context(), rates))
}

func rollUp(t *testing.T, db *database.DB, hours ...int) {
	t.Helper()
	for _, h := range hours {
		_, err := database.NewMetricsRollupSource(db).
			RollupHour(t.Context(), metricStart().Add(time.Duration(h)*time.Hour))
		require.NoError(t, err)
	}
}

// TestReportsMatchWhateverIsRolledUp reads the same window with nothing rolled
// up, with an hour the retention engine missed, and with everything rolled up.
// The window starts and ends inside an hour, which only the samples can split.
func TestReportsMatchWhateverIsRolledUp(t *testing.T) {
	db, cleanup := testDB(t)
	defer cleanup()
	recordRates(t, db)
	repo := database.NewReportMetricsRepository(db)
	window := reporting.DateRange{Start: metricStart().Add(25 * time.Minute), End: metricStart().Add(215 * time.Minute)}

	health, err := repo.InterfaceHealth(t.Context(), window, nil)
	require.NoError(t, err)
	require.Len(t, health, 2)
	require.InDelta(t, 16, health[0].PeakUtilization, 1e-9)
	capacity, err := repo.InterfaceUtilizationHistory(t.Context(), window)
	require.NoError(t, err)
	require.Len(t, capacity, 2)
	require.Len(t, capacity[0].Hours, 4)

	for _, hours := range [][]int{{0, 2}, {1, 3}} {
		rollUp(t, db, hours...)
		again, healthErr := repo.InterfaceHealth(t.Context(), window, nil)
		require.NoError(t, healthErr)
		require.Len(t, again, len(health))
		for i := range health {
			require.InDelta(t, health[i].PeakUtilization, again[i].PeakUtilization, 1e-9)
			require.InDelta(t, health[i].AvgInUtilization, again[i].AvgInUtilization, 1e-9)
			require.InDelta(t, health[i].AvgOutUtilization, again[i].AvgOutUtilization, 1e-9)
			require.InDelta(t, health[i].InErrors, again[i].InErrors, 1e-9)
		}
		hourly, capacityErr := repo.InterfaceUtilizationHistory(t.Context(), window)
		require.NoError(t, capacityErr)
		require.Equal(t, capacity, hourly)
	}
}

// TestChartsFallBackToRollups removes the first samples, as the upgrade to
// compact storage does, and expects one point for each hour that is gone.
func TestChartsFallBackToRollups(t *testing.T) {
	db, cleanup := testDB(t)
	defer cleanup()
	recordRates(t, db)
	var results []sla.Result
	for i := range 24 {
		results = append(results, sla.Result{
			ClientID: database.DefaultClientID, TargetID: "sw", Index: 1,
			At: metricStart().Add(time.Duration(i) * 10 * time.Minute),
			Points: []sla.Point{
				{Type: sla.MetricCompleted, Value: float64(i % 2)},
				{Type: sla.MetricRTT, Value: float64(i)},
			},
		})
	}
	require.NoError(t, db.Metrics().RecordSLAResults(t.Context(), results))
	rollUp(t, db, 0, 1, 2, 3)
	_, err := db.Metrics().DeleteOlderThan(t.Context(), metricStart().Add(150*time.Minute))
	require.NoError(t, err)

	from, to := metricStart().Add(-time.Hour), metricStart().Add(4*time.Hour)
	rates, err := db.Metrics().InterfaceRates(t.Context(), database.DefaultClientID, "sw", 1, from, to)
	require.NoError(t, err)
	require.Len(t, rates, 2+9, "two hours from the rollup, then the polls that are left")
	require.Equal(t, metricStart().Add(30*time.Minute), rates[0].At)
	require.InDelta(t, (0+1+4+9+16+8)/6.0, *rates[0].InUtilization, 1e-9, "the mean")
	require.InDelta(t, 1.6, rates[0].InErrors, 1e-9, "the peak")
	require.Equal(t, metricStart().Add(150*time.Minute), rates[2].At)

	runs, err := db.Metrics().IPSLARuns(t.Context(), database.DefaultClientID, "sw", 1, from, to)
	require.NoError(t, err)
	require.Len(t, runs, 2+9)
	require.Equal(t, 6, runs[0].Runs)
	require.InDelta(t, 50, runs[0].CompletedPct, 1e-9)
	require.InDelta(t, 2.5, *runs[0].RTTMs, 1e-9)
	require.Equal(t, 1, runs[2].Runs)
}

// TestSampleWithinTheSameSecondReplaces: a series has one value a second.
func TestSampleWithinTheSameSecondReplaces(t *testing.T) {
	db, cleanup := testDB(t)
	defer cleanup()
	rate := ifrate.Rate{ClientID: database.DefaultClientID, TargetID: "sw", IfIndex: 1, At: metricStart(), InErrors: 1}
	again := rate
	again.At, again.InErrors = metricStart().Add(time.Second/2), 3
	require.NoError(t, db.Metrics().RecordInterfaceRates(t.Context(), []ifrate.Rate{rate, again}))
	peaks, err := db.Metrics().InterfaceErrorPeaks(
		t.Context(), database.DefaultClientID, "sw", 1, metricStart().Add(-time.Minute), metricStart())
	require.NoError(t, err)
	require.Equal(t, ifrate.ErrorPeaks{Polls: 1, InErrors: 3}, peaks)
}
