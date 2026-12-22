package orchestrator

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/polling/observation"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/iftable"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/sink"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/ifrate"
)

// TestRatingSinkPersistsRatesAcrossPolls drives the production publisher
// with a real database through three steady polls, an agent restart and a
// recovery poll. Every if_table observation lands in snmp_observations; the
// metrics store holds one rate per interval except the one spanning the
// restart, and none of them is negative. The port's dot3Stats FCS counter
// rates the same way; a counter the agent never served stores nothing. The
// port's line rate turns its octet rates into utilization.
func TestRatingSinkPersistsRatesAcrossPolls(t *testing.T) {
	t.Parallel()
	db, err := database.Open(dbtest.Path(t))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	observer := &rateObserver{}
	pub := ratingSink{
		Sink:      sink.New(db.SNMPObservations(), nil, nil),
		rater:     ifrate.NewRater(),
		metrics:   db.Metrics(),
		anomalies: observer,
	}
	start := time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC)
	polls := []struct {
		upTime   uint32
		inOctets uint64
		inErrors uint64
		fcs      uint64
	}{
		{100_000, 1_000, 0, 0},
		{106_000, 61_000, 60, 30},
		{112_000, 121_000, 120, 60},
		{118_000, 181_000, 180, 90},
		{500, 10, 0, 0}, // agent restarted: counters back near zero
		{6_500, 60_010, 60, 30},
	}
	for i, p := range polls {
		upTime := p.upTime
		obs := iftable.Observation{
			ClientID:   "default",
			TargetID:   "sw-1",
			ObservedAt: start.Add(time.Duration(i) * time.Minute),
			SysUpTime:  &upTime,
			Rows: []iftable.Row{{
				IfIndex:  3,
				IfName:   "Gi0/3",
				SpeedBps: 10_000,
				Counters: iftable.Counters{
					InOctets: p.inOctets, InErrors: p.inErrors,
					EtherLike: map[string]uint64{iftable.Dot3FCSErrors: p.fcs},
				},
			}},
		}
		if pubErr := pub.PublishIfTable(ctx, obs); pubErr != nil {
			t.Fatalf("poll %d: %v", i, pubErr)
		}
	}

	// The anomaly rules read the rates the sink stored, poll by poll: none for
	// the first poll and none across the restart.
	if want := []int{0, 1, 1, 1, 0, 1}; !slices.Equal(observer.rates, want) {
		t.Errorf("rates handed to the anomaly rules per poll = %v, want %v", observer.rates, want)
	}

	stored, err := db.SNMPObservations().List(ctx, observation.Since(sink.KindIfTable, start, start, 0))
	if err != nil {
		t.Fatalf("list observations: %v", err)
	}
	if len(stored) != len(polls) {
		t.Errorf("if_table observations = %d, want %d", len(stored), len(polls))
	}

	for _, tc := range []struct {
		metric string
		want   float64
	}{
		{ifrate.MetricInOctets, 1000},
		{ifrate.MetricInErrors, 1},
		{ifrate.MetricOutOctets, 0},
		{ifrate.MetricInUtilization, 80},
		{ifrate.MetricOutUtilization, 0},
		{ifrate.MetricDot3FCSErrors, 0.5},
	} {
		got := storedValues(t, db, "sw-1/3", tc.metric)
		if len(got) != 4 {
			t.Fatalf("%s samples = %d, want 4 (five intervals, one across the restart)", tc.metric, len(got))
		}
		for _, v := range got {
			if v != tc.want {
				t.Errorf("%s = %v, want %v", tc.metric, v, tc.want)
			}
		}
	}

	unserved := storedValues(t, db, "sw-1/3", ifrate.MetricDot3SymbolErrors)
	if len(unserved) != 0 {
		t.Errorf("%s samples = %d, want none for a counter the agent never served",
			ifrate.MetricDot3SymbolErrors, len(unserved))
	}
}

// rateObserver records how many rates each interface-table publish handed to
// the anomaly rules.
type rateObserver struct {
	noAnomalies

	rates []int
}

func (o *rateObserver) ObserveIfTable(_ context.Context, _ iftable.Observation, rates []ifrate.Rate) {
	o.rates = append(o.rates, len(rates))
}

// storedValues returns one series' values, smallest first.
func storedValues(t *testing.T, db *database.DB, target, metric string) []float64 {
	t.Helper()
	rows, err := db.Query(t.Context(), `
		SELECT m.value FROM metric_series s JOIN metric_samples m ON m.series_id = s.id
		WHERE s.target_id = ? AND s.metric_type = ? ORDER BY m.value`, target, metric)
	if err != nil {
		t.Fatalf("query %s: %v", metric, err)
	}
	defer func() { _ = rows.Close() }()
	var values []float64
	for rows.Next() {
		var v float64
		if err = rows.Scan(&v); err != nil {
			t.Fatalf("scan %s: %v", metric, err)
		}
		values = append(values, v)
	}
	if err = rows.Err(); err != nil {
		t.Fatalf("read %s: %v", metric, err)
	}
	return values
}
