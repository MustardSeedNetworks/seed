package ifrate_test

import (
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/timeseries/ifrate"
)

func t0() time.Time { return time.Date(2026, 10, 4, 12, 0, 0, 0, time.UTC) }

// snap builds a one-interface snapshot of target "t1" taken secs after t0.
func snap(secs int, upTime uint32, rd ifrate.Reading) ifrate.Snapshot {
	rd.IfIndex = 1
	return ifrate.Snapshot{
		ClientID:  "c1",
		TargetID:  "t1",
		At:        t0().Add(time.Duration(secs) * time.Second),
		SysUpTime: &upTime,
		Readings:  []ifrate.Reading{rd},
	}
}

func TestRaterObserve(t *testing.T) {
	t.Parallel()
	base := ifrate.Reading{
		InOctets: 1000, OutOctets: 2000,
		InErrors: 10, OutErrors: 20, InDiscards: 30, OutDiscards: 40,
	}
	advanced := ifrate.Reading{
		InOctets: 7000, OutOctets: 14000,
		InErrors: 16, OutErrors: 32, InDiscards: 36, OutDiscards: 46,
	}
	tests := []struct {
		name   string
		second ifrate.Snapshot
		want   *ifrate.Rate
	}{
		{
			name:   "rates over the interval",
			second: snap(60, 106000, advanced),
			want: &ifrate.Rate{
				Octets:   &ifrate.Octets{In: 100, Out: 200},
				InErrors: 0.1, OutErrors: 0.2, InDiscards: 0.1, OutDiscards: 0.1,
			},
		},
		{
			name: "one 32-bit wrap",
			second: snap(10, 101000, ifrate.Reading{
				InOctets: 999, OutOctets: 2000,
				InErrors: 10, OutErrors: 20, InDiscards: 30, OutDiscards: 40,
			}),
			want: &ifrate.Rate{Octets: &ifrate.Octets{In: float64(math.MaxUint32-1000+999+1) / 10}},
		},
		{
			name:   "agent restart: sysUpTime went backwards",
			second: snap(60, 500, ifrate.Reading{InOctets: 5}),
		},
		{
			name: "counters cleared: ifCounterDiscontinuityTime moved",
			second: snap(60, 106000, ifrate.Reading{
				InOctets: 5, OutOctets: 5, Discontinuity: 105000,
			}),
		},
		{
			name: "octet width changed between polls",
			second: snap(60, 106000, ifrate.Reading{
				InOctets: 7000, OutOctets: 14000, WideOctets: true,
				InErrors: 16, OutErrors: 32, InDiscards: 36, OutDiscards: 46,
			}),
		},
		{
			name:   "no time elapsed",
			second: snap(0, 100000, advanced),
		},
		{
			name: "interface not in the previous snapshot",
			second: func() ifrate.Snapshot {
				s := snap(60, 106000, advanced)
				s.Readings[0].IfIndex = 2
				return s
			}(),
		},
		{
			name: "sysUpTime not served",
			second: func() ifrate.Snapshot {
				s := snap(60, 0, advanced)
				s.SysUpTime = nil
				return s
			}(),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := ifrate.NewRater()
			if got := r.Observe(snap(0, 100000, base)); got != nil {
				t.Fatalf("first snapshot rated %+v, want only a baseline", got)
			}
			got := r.Observe(tt.second)
			if tt.want == nil {
				if len(got) != 0 {
					t.Errorf("rates = %+v, want none", got)
				}
				return
			}
			want := *tt.want
			want.ClientID, want.TargetID, want.IfIndex, want.At = "c1", "t1", 1, tt.second.At
			if len(got) != 1 || !reflect.DeepEqual(got[0], want) {
				t.Errorf("rates = %+v, want [%+v]", got, want)
			}
		})
	}
}

func TestRater64BitOctets(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		in     uint64
		upTime uint32
		wantOK bool
	}{
		{"advances past 2^32", 1<<40 + 6000, 106000, true},
		{"smaller value is a reset, not a wrap", 1 << 39, 106000, false},
		// The kernel's counters outlive an SNMP agent restart, so the value
		// can still rise while sysUpTime starts over.
		{"agent restart with the counter still rising", 1<<40 + 6000, 500, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := ifrate.NewRater()
			r.Observe(snap(0, 100000, ifrate.Reading{InOctets: 1 << 40, WideOctets: true}))
			got := r.Observe(snap(60, tt.upTime, ifrate.Reading{InOctets: tt.in, WideOctets: true}))
			if (len(got) == 1) != tt.wantOK {
				t.Fatalf("rates = %+v, want rated=%v", got, tt.wantOK)
			}
			if tt.wantOK && got[0].Octets.In != 100 {
				t.Errorf("Octets.In = %v, want 100", got[0].Octets.In)
			}
		})
	}
}

// TestRaterResetSeries is the row acceptance in miniature: three steady
// samples, a counter reset, then steady again. No sample may be negative
// or spike, and the reset costs exactly one rate.
func TestRaterResetSeries(t *testing.T) {
	t.Parallel()
	series := []struct {
		secs   int
		upTime uint32
		octets uint64
	}{
		{0, 100000, 0},
		{60, 106000, 60_000},
		{120, 112000, 120_000},
		{180, 118000, 180_000},
		{240, 1000, 500}, // agent rebooted
		{300, 7000, 60_500},
	}
	r := ifrate.NewRater()
	var got []float64
	for _, s := range series {
		for _, rate := range r.Observe(snap(s.secs, s.upTime, ifrate.Reading{InOctets: s.octets})) {
			got = append(got, rate.Octets.In)
		}
	}
	want := []float64{1000, 1000, 1000, 1000}
	if len(got) != len(want) {
		t.Fatalf("rates = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("rate[%d] = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestRaterKeepsTargetsApart(t *testing.T) {
	t.Parallel()
	r := ifrate.NewRater()
	a := snap(0, 100000, ifrate.Reading{InOctets: 0})
	b := snap(0, 100000, ifrate.Reading{InOctets: 0})
	b.TargetID = "t2"
	r.Observe(a)
	r.Observe(b)
	b2 := snap(60, 106000, ifrate.Reading{InOctets: 600})
	b2.TargetID = "t2"
	got := r.Observe(b2)
	if len(got) != 1 || got[0].TargetID != "t2" || got[0].Octets.In != 10 {
		t.Errorf("rates = %+v, want t2 at 10 octets/s", got)
	}
}

func TestRateServesAllSixPoints(t *testing.T) {
	t.Parallel()
	pts := ifrate.Rate{
		Octets:   &ifrate.Octets{In: 1, Out: 2},
		InErrors: 3, OutErrors: 4, InDiscards: 5, OutDiscards: 6,
	}.Points()
	want := []ifrate.Point{
		{ifrate.MetricInOctets, ifrate.UnitOctets, 1},
		{ifrate.MetricOutOctets, ifrate.UnitOctets, 2},
		{ifrate.MetricInErrors, ifrate.UnitPackets, 3},
		{ifrate.MetricOutErrors, ifrate.UnitPackets, 4},
		{ifrate.MetricInDiscards, ifrate.UnitPackets, 5},
		{ifrate.MetricOutDiscards, ifrate.UnitPackets, 6},
	}
	if len(pts) != len(want) {
		t.Fatalf("points = %+v", pts)
	}
	for i := range want {
		if pts[i] != want[i] {
			t.Errorf("point[%d] = %+v, want %+v", i, pts[i], want[i])
		}
	}
}

func TestRaterEtherLike(t *testing.T) {
	t.Parallel()
	const fcs, late = ifrate.MetricDot3FCSErrors, ifrate.MetricDot3LateCollisions
	tests := []struct {
		name     string
		first    map[string]uint64
		second   map[string]uint64
		upTime   uint32
		discont  uint32
		want     map[string]float64
		wantNone bool
	}{
		{
			name:   "rated over the interval",
			first:  map[string]uint64{fcs: 100, late: 7},
			second: map[string]uint64{fcs: 160, late: 7},
			upTime: 106000,
			want:   map[string]float64{fcs: 1, late: 0},
		},
		{
			name:     "a smaller value is an unsignalled reset, not a wrap",
			first:    map[string]uint64{fcs: 50},
			second:   map[string]uint64{fcs: 0},
			upTime:   106000,
			wantNone: true,
		},
		{
			name:   "a counter in only one reading is not rated",
			first:  map[string]uint64{fcs: 100},
			second: map[string]uint64{fcs: 160, late: 3},
			upTime: 106000,
			want:   map[string]float64{fcs: 1},
		},
		{
			name:   "an interface that is not Ethernet",
			upTime: 106000,
		},
		{
			name:     "agent restart drops the EtherLike rates with the rest",
			first:    map[string]uint64{fcs: 100},
			second:   map[string]uint64{fcs: 160},
			upTime:   500,
			wantNone: true,
		},
		{
			name:     "a counters clear drops the EtherLike rates with the rest",
			first:    map[string]uint64{fcs: 100},
			second:   map[string]uint64{fcs: 1},
			upTime:   106000,
			discont:  105000,
			wantNone: true,
		},
		{
			name:     "a value wider than a Counter32 drops the interval",
			first:    map[string]uint64{fcs: 100},
			second:   map[string]uint64{fcs: 1 << 33},
			upTime:   106000,
			wantNone: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := ifrate.NewRater()
			r.Observe(snap(0, 100000, ifrate.Reading{EtherLike: tt.first}))
			got := r.Observe(snap(60, tt.upTime, ifrate.Reading{EtherLike: tt.second, Discontinuity: tt.discont}))
			if tt.wantNone {
				if len(got) != 0 {
					t.Errorf("rates = %+v, want none", got)
				}
				return
			}
			if len(got) != 1 || !reflect.DeepEqual(got[0].EtherLike, tt.want) {
				t.Errorf("rates = %+v, want EtherLike %v", got, tt.want)
			}
		})
	}
}

func TestRatePointsAppendServedEtherLike(t *testing.T) {
	t.Parallel()
	pts := ifrate.Rate{Octets: &ifrate.Octets{}, EtherLike: map[string]float64{
		ifrate.MetricDot3SymbolErrors: 2,
		ifrate.MetricDot3FCSErrors:    1,
	}}.Points()
	want := []ifrate.Point{
		{ifrate.MetricDot3FCSErrors, ifrate.UnitFrames, 1},
		{ifrate.MetricDot3SymbolErrors, ifrate.UnitEvents, 2},
	}
	if len(pts) != 6+len(want) || !reflect.DeepEqual(pts[6:], want) {
		t.Errorf("points = %+v, want the six interface rates then %+v", pts, want)
	}
}

func TestRaterLineRate(t *testing.T) {
	t.Parallel()
	const (
		gig     = 1_000_000_000
		gigFull = gig / 8 * 60 // octets a 1 Gb/s link carries in 60 s
	)
	tests := []struct {
		name       string
		speedBps   uint64
		ifType     uint32
		wide       bool
		in, out    uint64
		wantOctets *ifrate.Octets
		wantNone   bool
	}{
		{
			name:     "saturated inbound, idle outbound",
			speedBps: gig, wide: true, in: gigFull,
			wantOctets: &ifrate.Octets{In: gig / 8, Utilization: &ifrate.Utilization{In: 100}},
		},
		{
			name:     "full duplex: each direction against the whole line rate",
			speedBps: gig, wide: true, in: gigFull, out: gigFull / 2,
			wantOctets: &ifrate.Octets{
				In: gig / 8, Out: gig / 16,
				Utilization: &ifrate.Utilization{In: 100, Out: 50},
			},
		},
		{
			name:     "timing skew past line rate reads as saturated",
			speedBps: gig, wide: true, in: gigFull / 100 * 105,
			wantOctets: &ifrate.Octets{In: gig / 8 * 1.05, Utilization: &ifrate.Utilization{In: 100}},
		},
		{
			// net-snmp's silent reset (#3004): a 2^32 jump on a 100 Mb/s
			// port is nine times what the line could carry.
			name:     "far above line rate is a reset, not traffic",
			speedBps: 100_000_000, wide: true, in: 1 << 32,
			wantNone: true,
		},
		{
			name: "unknown line rate: rated, no utilization",
			wide: true, in: 6000,
			wantOctets: &ifrate.Octets{In: 100},
		},
		{
			name:     "saturated ifSpeed without ifHighSpeed is not a line rate",
			speedBps: math.MaxUint32, wide: true, in: 1 << 40,
			wantOctets: &ifrate.Octets{In: float64(1<<40) / 60},
		},
		{
			// #4155: Linux reports lo at 10 Mb/s; its traffic is not a
			// share of that, and more of it than 10 Mb/s is not a reset.
			name:     "loopback: rated past its placeholder speed, no utilization",
			speedBps: 10_000_000, ifType: 24, wide: true, in: 6_000_000_000,
			wantOctets: &ifrate.Octets{In: 100_000_000},
		},
		{
			name:     "tunnel: no utilization",
			speedBps: 100_000_000, ifType: 131, wide: true, in: 6000,
			wantOctets: &ifrate.Octets{In: 100},
		},
		{
			name:     "Ethernet at the same speed is still bounded",
			speedBps: 10_000_000, ifType: 6, wide: true, in: 6_000_000_000,
			wantNone: true,
		},
		{
			name:     "32-bit counter the line could wrap twice is not rated",
			speedBps: gig, in: 6000,
		},
		{
			name:     "32-bit counter on a line too slow to wrap twice",
			speedBps: 100_000_000, in: 750_000_000,
			wantOctets: &ifrate.Octets{In: 12_500_000, Utilization: &ifrate.Utilization{In: 100}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := ifrate.NewRater()
			r.Observe(snap(0, 100000, ifrate.Reading{SpeedBps: tt.speedBps, IfType: tt.ifType, WideOctets: tt.wide}))
			got := r.Observe(snap(60, 106000, ifrate.Reading{
				SpeedBps: tt.speedBps, IfType: tt.ifType, WideOctets: tt.wide,
				InOctets: tt.in, OutOctets: tt.out, InErrors: 60,
			}))
			if tt.wantNone {
				if len(got) != 0 {
					t.Errorf("rates = %+v, want none", got)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("rates = %+v, want one", got)
			}
			if !reflect.DeepEqual(got[0].Octets, tt.wantOctets) {
				t.Errorf("Octets = %+v, want %+v", got[0].Octets, tt.wantOctets)
			}
			if got[0].InErrors != 1 {
				t.Errorf("InErrors = %v, want 1: an unrated octet counter keeps the error rates", got[0].InErrors)
			}
		})
	}
}

func TestRatePointsOctetsAndUtilization(t *testing.T) {
	t.Parallel()
	errorPoints := []ifrate.Point{
		{ifrate.MetricInErrors, ifrate.UnitPackets, 0},
		{ifrate.MetricOutErrors, ifrate.UnitPackets, 0},
		{ifrate.MetricInDiscards, ifrate.UnitPackets, 0},
		{ifrate.MetricOutDiscards, ifrate.UnitPackets, 0},
	}
	tests := []struct {
		name   string
		octets *ifrate.Octets
		want   []ifrate.Point
	}{
		{name: "octets not rated", want: errorPoints},
		{
			name:   "octets without a line rate",
			octets: &ifrate.Octets{In: 1, Out: 2},
			want: append([]ifrate.Point{
				{ifrate.MetricInOctets, ifrate.UnitOctets, 1},
				{ifrate.MetricOutOctets, ifrate.UnitOctets, 2},
			}, errorPoints...),
		},
		{
			name:   "octets and utilization",
			octets: &ifrate.Octets{In: 1, Out: 2, Utilization: &ifrate.Utilization{In: 30, Out: 40}},
			want: append([]ifrate.Point{
				{ifrate.MetricInOctets, ifrate.UnitOctets, 1},
				{ifrate.MetricOutOctets, ifrate.UnitOctets, 2},
				{ifrate.MetricInUtilization, ifrate.UnitPercent, 30},
				{ifrate.MetricOutUtilization, ifrate.UnitPercent, 40},
			}, errorPoints...),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := (ifrate.Rate{Octets: tt.octets}).Points(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("points = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestRaterUnsignalledReset pins D-SEED-175 with the #3004 net-snmp repro:
// the agent cleared the interface's counters, moved neither sysUpTime nor
// ifCounterDiscontinuityTime, and served ifHCInOctets 2^32 higher. The error
// counter falling with it is the only in-band sign of the reset.
func TestRaterUnsignalledReset(t *testing.T) {
	t.Parallel()
	const tenGig = 10_000_000_000
	reading := func(octets, inErrors uint64) ifrate.Reading {
		return ifrate.Reading{InOctets: octets, WideOctets: true, InErrors: inErrors, SpeedBps: tenGig}
	}
	tests := []struct {
		name      string
		readings  [3]ifrate.Reading
		wantRates []float64
	}{
		{
			name:      "an error counter that falls withholds the interval, octets included",
			readings:  [3]ifrate.Reading{reading(1501619, 50), reading(4295106468, 0), reading(4295274344, 0)},
			wantRates: []float64{6715},
		},
		{
			name:      "an error counter that falls alone gives no 4.29e9 spike",
			readings:  [3]ifrate.Reading{reading(1000, 50), reading(1000, 0), reading(1000, 3)},
			wantRates: []float64{0},
		},
		{
			name: "a real 64-bit octet count past 2^32 with errors unchanged still rates",
			readings: [3]ifrate.Reading{
				reading(1<<32-1_000_000, 50), reading(1<<32+500_000, 50), reading(1<<32+1_000_000, 50),
			},
			wantRates: []float64{60000, 20000},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := ifrate.NewRater()
			var got []float64
			for i, rd := range tt.readings {
				for _, rate := range r.Observe(snap(25*i, uint32(10825+2500*i), rd)) {
					got = append(got, math.Round(rate.Octets.In*10)/10)
					if rate.InErrors > 1 {
						t.Errorf("InErrors = %v, want no spike", rate.InErrors)
					}
				}
			}
			if !reflect.DeepEqual(got, tt.wantRates) {
				t.Errorf("octet rates = %v, want %v", got, tt.wantRates)
			}
		})
	}
}
