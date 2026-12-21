package iftable_test

import (
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/iftable"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/ifrate"
)

// The rater sees each row's ifType, so a loopback's placeholder ifSpeed
// makes no utilization (#4155) while an Ethernet port at the same speed does.
func TestRateSnapshotCarriesIfType(t *testing.T) {
	t.Parallel()
	const tenMbps = 10_000_000
	obs := func(at time.Time, up, octets uint64) iftable.Observation {
		sysUp := uint32(up)
		return iftable.Observation{
			TargetID: "udm", ObservedAt: at, SysUpTime: &sysUp,
			Rows: []iftable.Row{
				{
					IfIndex:  1,
					IfType:   24,
					SpeedBps: tenMbps,
					Counters: iftable.Counters{InOctets: octets, HCOctets: true},
				},
				{
					IfIndex:  2,
					IfType:   6,
					SpeedBps: tenMbps,
					Counters: iftable.Counters{InOctets: octets, HCOctets: true},
				},
			},
		}
	}
	start := time.Unix(1_700_000_000, 0)
	r := ifrate.NewRater()
	r.Observe(obs(start, 100000, 0).RateSnapshot())
	rates := r.Observe(obs(start.Add(time.Minute), 106000, 6_000_000).RateSnapshot())

	got := map[uint32]*ifrate.Octets{}
	for _, rt := range rates {
		got[rt.IfIndex] = rt.Octets
	}
	if lo := got[1]; lo == nil || lo.Utilization != nil {
		t.Errorf("loopback octets = %+v, want a rate without utilization", lo)
	}
	if eth := got[2]; eth == nil || eth.Utilization == nil {
		t.Errorf("Ethernet octets = %+v, want a utilization", eth)
	}
}
