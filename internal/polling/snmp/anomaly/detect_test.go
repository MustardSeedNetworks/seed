package snmpanomaly_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	snmpanomaly "github.com/MustardSeedNetworks/seed/internal/polling/snmp/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/hostresources"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/iftable"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/stp"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/sysinfo"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/ifrate"
)

const target = "t1"

func defs(dets []anomaly.Detection) []string {
	out := make([]string, 0, len(dets))
	for _, d := range dets {
		out = append(out, d.DefKey)
	}
	return out
}

// Every def the rules raise must be in the catalog, or the engine drops it.
func TestCatalogIsValid(t *testing.T) {
	t.Parallel()
	_, err := anomaly.NewCatalog(snmpanomaly.Defs()...)
	require.NoError(t, err)
}

func ifObs(oper int) iftable.Observation {
	return iftable.Observation{
		TargetID: target,
		Rows:     []iftable.Row{{IfIndex: 3, IfName: "Gi0/3", IfOper: oper}},
	}
}

// One NIAC fault, one finding: an FCS fault counts in ifInErrors too, so it
// must not also raise the generic interface-error finding.
func TestInterfaceRulesMapOneCauseToOneFinding(t *testing.T) {
	t.Parallel()

	util := func(in, out float64) *ifrate.Octets {
		return &ifrate.Octets{Utilization: &ifrate.Utilization{In: in, Out: out}}
	}
	for _, tc := range []struct {
		name string
		rate ifrate.Rate
		want []string
		sev  anomaly.Severity
	}{
		{"clean", ifrate.Rate{Octets: util(10, 10)}, []string{}, ""},
		{"fcs only", ifrate.Rate{
			InErrors:  1,
			EtherLike: map[string]float64{ifrate.MetricDot3FCSErrors: 1},
		}, []string{snmpanomaly.DefFCSErrors}, ""},
		{
			"fcs and other receive errors",
			ifrate.Rate{
				InErrors:  1 + 10.0/60,
				EtherLike: map[string]float64{ifrate.MetricDot3FCSErrors: 1},
			},
			[]string{snmpanomaly.DefFCSErrors, snmpanomaly.DefInterfaceErrors},
			"",
		},
		{
			"generic errors",
			ifrate.Rate{InErrors: 0.1, OutErrors: 0.1},
			[]string{snmpanomaly.DefInterfaceErrors},
			"",
		},
		{"errors just under", ifrate.Rate{InErrors: 9.0 / 60}, []string{}, ""},
		{"discards", ifrate.Rate{InDiscards: 0.5}, []string{snmpanomaly.DefPacketDiscards}, ""},
		{"discards just under", ifrate.Rate{InDiscards: 29.0 / 60}, []string{}, ""},
		{"busy", ifrate.Rate{Octets: util(20, 80)}, []string{snmpanomaly.DefHighUtilization}, ""},
		{
			"saturated",
			ifrate.Rate{Octets: util(96, 10)},
			[]string{snmpanomaly.DefHighUtilization},
			anomaly.SeverityCritical,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.rate.IfIndex = 3
			dets := snmpanomaly.NewDetector().IfTable(ifObs(1), []ifrate.Rate{tc.rate})
			require.ElementsMatch(t, tc.want, defs(dets))
			for _, d := range dets {
				require.Equal(t, anomaly.SubjectRef{Kind: anomaly.SubjectInterface, ID: "t1/Gi0/3"}, d.Subject)
				require.Equal(t, tc.sev, d.Severity)
				require.Contains(t, d.Evidence[snmpanomaly.EvidenceFinding], "Gi0/3")
				require.NotEmpty(t, d.Evidence[snmpanomaly.EvidenceThreshold])
			}
		})
	}
}

// A port the agent says runs half duplex is a finding from the first poll:
// it is a state, not a rate, so it needs no second sample. Only an up port
// is judged, and full or unknown duplex is not a finding.
func TestHalfDuplexPort(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		oper   int
		duplex iftable.Duplex
		want   []string
	}{
		{"half and up", 1, iftable.DuplexHalf, []string{snmpanomaly.DefHalfDuplex}},
		{"full", 1, iftable.DuplexFull, []string{}},
		{"unknown", 1, iftable.DuplexUnknown, []string{}},
		{"not served", 1, iftable.DuplexNotServed, []string{}},
		{"half but down", 2, iftable.DuplexHalf, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			obs := ifObs(tc.oper)
			obs.Rows[0].Duplex = tc.duplex
			dets := snmpanomaly.NewDetector().IfTable(obs, nil)
			require.ElementsMatch(t, tc.want, defs(dets))
			for _, d := range dets {
				require.Equal(t, anomaly.SubjectRef{Kind: anomaly.SubjectInterface, ID: "t1/Gi0/3"}, d.Subject)
				require.Contains(t, d.Evidence[snmpanomaly.EvidenceFinding], "Gi0/3")
				require.Contains(t, d.Evidence[snmpanomaly.EvidenceFinding], "half duplex")
				require.Equal(t, "half", d.Evidence["duplex"])
			}
		})
	}
}

func TestADownPortIsNotJudged(t *testing.T) {
	t.Parallel()
	dets := snmpanomaly.NewDetector().IfTable(ifObs(2),
		[]ifrate.Rate{{IfIndex: 3, InErrors: 100, InDiscards: 100}})
	require.Empty(t, dets)
}

func TestRestartIsAnUptimeRegressionNotAWrap(t *testing.T) {
	t.Parallel()

	obs := func(ticks uint32) sysinfo.Observation {
		return sysinfo.Observation{TargetID: target, SysName: "core-sw", SysUpTimeTicks: ticks}
	}
	d := snmpanomaly.NewDetector()
	require.Empty(t, d.SysInfo(obs(500_000)), "the first poll only sets the baseline")
	require.Empty(t, d.SysInfo(obs(530_000)))
	dets := d.SysInfo(obs(1_000))
	require.Equal(t, []string{snmpanomaly.DefDeviceRebooted}, defs(dets))
	require.Equal(t, "core-sw", dets[0].Evidence[snmpanomaly.EvidenceDevice])
	require.Contains(t, dets[0].Evidence[snmpanomaly.EvidenceFinding], "1h28m20s to 10s")

	wrap := snmpanomaly.NewDetector()
	wrap.SysInfo(obs(1<<32 - 1_000))
	require.Empty(t, wrap.SysInfo(obs(29_000)), "a TimeTicks wrap is not a restart")
}

func TestHostResourceThresholds(t *testing.T) {
	t.Parallel()

	gib := uint64(1 << 30)
	obs := hostresources.Observation{
		TargetID:   target,
		Processors: []hostresources.Processor{{Index: 1, LoadPct: 95}, {Index: 2, LoadPct: 95}},
		Storage: []hostresources.Storage{
			{
				Index:       1,
				TypeOID:     hostresources.StorageTypeRAM,
				Description: "RAM",
				SizeBytes:   100 * gib,
				UsedBytes:   86 * gib,
			},
			{
				Index:       2,
				TypeOID:     hostresources.StorageTypeFixedDisk,
				Description: "/",
				SizeBytes:   100 * gib,
				UsedBytes:   99 * gib,
			},
			{
				Index:       3,
				TypeOID:     hostresources.StorageTypeFixedDisk,
				Description: "/var",
				SizeBytes:   100 * gib,
				UsedBytes:   84 * gib,
			},
			{
				Index:       4,
				TypeOID:     hostresources.StorageTypeVirtualMemory,
				Description: "swap",
				SizeBytes:   10 * gib,
				UsedBytes:   10 * gib,
			},
			{
				Index:       5,
				TypeOID:     hostresources.StorageTypeFlashMemory,
				Description: "flash:",
				SizeBytes:   1 * gib,
				UsedBytes:   gib * 9 / 10,
			},
			// Read full by design or kernel accounting: never judged.
			{
				Index:       6,
				TypeOID:     hostresources.StorageTypeCompactDisc,
				Description: "/media/cdrom",
				SizeBytes:   gib,
				UsedBytes:   gib,
			},
			{
				Index:       7,
				TypeOID:     hostresources.StorageTypeOther,
				Description: "Shared memory",
				SizeBytes:   gib,
				UsedBytes:   gib,
			},
		},
	}
	dets := snmpanomaly.NewDetector().HostResources(obs)
	got := map[string]anomaly.Severity{}
	for _, d := range dets {
		got[d.DefKey+" "+d.Subject.ID] = d.Severity
	}
	require.Equal(t, map[string]anomaly.Severity{
		snmpanomaly.DefHighCPU + " t1":              anomaly.SeverityCritical,
		snmpanomaly.DefHighMemory + " t1/storage/1": "",
		snmpanomaly.DefHighDisk + " t1/storage/2":   anomaly.SeverityCritical,
		snmpanomaly.DefHighMemory + " t1/storage/4": anomaly.SeverityCritical,
		snmpanomaly.DefHighDisk + " t1/storage/5":   "",
	}, got)
}

// net-snmp's Linux agent counts buffers and page cache in the "Physical
// memory" and "Virtual memory" rows' hrStorageUsed, and reports both as their
// own "other" rows. The memory rule judges what processes hold, so it takes
// them back out. The figures are a Synology DS214se's walk, in KiB.
func TestHighMemoryExcludesNetSNMPBuffersAndCache(t *testing.T) {
	t.Parallel()

	const kib = 1024
	row := func(index uint32, typeOID, descr string, size, used uint64) hostresources.Storage {
		return hostresources.Storage{
			Index: index, TypeOID: typeOID, Description: descr,
			AllocationUnits: kib, SizeBytes: size * kib, UsedBytes: used * kib,
		}
	}
	physical := row(1, hostresources.StorageTypeRAM, "Physical memory", 248508, 215960)
	virtual := row(3, hostresources.StorageTypeVirtualMemory, "Virtual memory", 2345592, 2250000)
	buffers := row(6, hostresources.StorageTypeOther, "Memory buffers", 248508, 8216)
	cached := row(7, hostresources.StorageTypeOther, "Cached memory", 100068, 100068)
	judge := func(storage ...hostresources.Storage) []string {
		var out []string
		for _, d := range snmpanomaly.NewDetector().HostResources(
			hostresources.Observation{TargetID: target, Storage: storage}) {
			out = append(out, d.DefKey+" "+d.Subject.ID+" "+d.Evidence[snmpanomaly.EvidenceFinding])
		}
		return out
	}

	require.Empty(t, judge(physical, buffers, cached),
		"86.9% used counting cache is 43.3% without it")
	require.Equal(t, []string{
		snmpanomaly.DefHighMemory + " t1/storage/3 Virtual memory 91.3% used of 2.2 GiB, threshold 85%.",
	}, judge(physical, virtual, buffers, cached), "virtual memory sheds the same cache")
	require.Equal(t, []string{
		snmpanomaly.DefHighMemory + " t1/storage/1 Physical memory 86.9% used of 0.2 GiB, threshold 85%.",
	}, judge(physical), "with no cache rows the used figure is judged as reported")

	// An agent whose used figure already leaves the cache out reports less
	// than buffers and cache together: nothing to take back.
	lean := row(1, hostresources.StorageTypeRAM, "Physical memory", 248508, 230000)
	bigCache := row(7, hostresources.StorageTypeOther, "Cached memory", 240000, 240000)
	require.Equal(t, []string{
		snmpanomaly.DefHighMemory + " t1/storage/1 Physical memory 92.6% used of 0.2 GiB, threshold 85%.",
	}, judge(lean, buffers, bigCache))
}

func TestTopologyChangeNeedsACountThatAdvanced(t *testing.T) {
	t.Parallel()

	obs := func(n uint32) stp.Observation {
		return stp.Observation{
			TargetID: target, ObservedAt: time.Unix(0, 0), TopologyChanges: n,
			Root: stp.BridgeID{Priority: 4096, Address: "00:00:5e:00:53:01"},
		}
	}
	d := snmpanomaly.NewDetector()
	require.Empty(t, d.STP(obs(7)))
	require.Empty(t, d.STP(obs(7)))
	dets := d.STP(obs(9))
	require.Equal(t, []string{snmpanomaly.DefSTPTopologyChange}, defs(dets))
	require.Equal(t, "2", dets[0].Evidence[snmpanomaly.EvidenceValue])
	require.Empty(t, d.STP(obs(1)), "a smaller count is a bridge restart, not a change")
}

// The topology change names the local ports that changed state, or says the
// change came from elsewhere when none did.
func TestTopologyChangeNamesThePortsThatMoved(t *testing.T) {
	t.Parallel()

	obs := func(n uint32, ports ...stp.Port) stp.Observation {
		return stp.Observation{
			TargetID: target, ObservedAt: time.Unix(0, 0), TopologyChanges: n, Ports: ports,
			Root: stp.BridgeID{Priority: 4096, Address: "00:00:5e:00:53:01"},
		}
	}
	fwd := func(port, ifIndex int) stp.Port {
		return stp.Port{Port: port, IfIndex: ifIndex, State: stp.StateForwarding}
	}
	d := snmpanomaly.NewDetector()
	require.Empty(t, d.STP(obs(4, fwd(1, 10001), fwd(2, 10002))))
	dets := d.STP(obs(6, fwd(1, 10001), stp.Port{Port: 2, IfIndex: 10002, State: stp.StateBlocking}))
	require.Len(t, dets, 1)
	require.Equal(t, "2 (ifIndex 10002) forwarding to blocking", dets[0].Evidence["portTransitions"])
	require.Contains(t, dets[0].Evidence[snmpanomaly.EvidenceFinding],
		"Local ports that changed state: 2 (ifIndex 10002) forwarding to blocking.")

	dets = d.STP(obs(7, fwd(1, 10001), stp.Port{Port: 2, IfIndex: 10002, State: stp.StateBlocking}))
	require.Len(t, dets, 1)
	require.Empty(t, dets[0].Evidence["portTransitions"])
	require.Contains(t, dets[0].Evidence[snmpanomaly.EvidenceFinding], "came from elsewhere in the tree")
}
