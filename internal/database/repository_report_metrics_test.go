package database_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/reporting"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/telemetry"
)

// newPerformanceRepo returns a repo over five hourly gateway samples, written
// as the telemetry engine writes them, and three speed tests. The oldest
// gateway sample got no reply, so it has no latency.
func newPerformanceRepo(t *testing.T) *database.ReportMetricsRepository {
	t.Helper()
	db, err := database.Open(dbtest.Path(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	now := time.Now()
	for i := range 5 {
		points := []telemetry.Point{
			{Type: telemetry.GatewayReachable, Value: 1, Unit: telemetry.UnitBool},
			{Type: telemetry.GatewayLossPct, Value: 10 * float64(i), Unit: telemetry.UnitPercent},
			{Type: telemetry.GatewayLatencyMs, Value: 10 + float64(i), Unit: telemetry.UnitMs},
		}
		if i == 4 {
			points = []telemetry.Point{
				{Type: telemetry.GatewayReachable, Value: 0, Unit: telemetry.UnitBool},
				{Type: telemetry.GatewayLossPct, Value: 100, Unit: telemetry.UnitPercent},
			}
		}
		require.NoError(t, db.Metrics().RecordTelemetry(t.Context(), telemetry.Sample{
			Interface: "eth0",
			At:        now.Add(-time.Duration(i) * time.Hour),
			Points:    points,
		}))
	}
	for i := range 3 {
		require.NoError(t, db.Metrics().RecordSpeedTest(t.Context(), &database.SpeedTestResult{
			InterfaceName: "eth0",
			DownloadMbps:  100 + 10*float64(i),
			UploadMbps:    50 + 5*float64(i),
			Timestamp:     now.Add(-time.Duration(i) * time.Hour).UTC(),
		}))
	}
	return database.NewReportMetricsRepository(db)
}

// TestPerformanceMetricsReadsGatewayTelemetry is #2623's gateway half: the
// report's latency, loss and uptime come from the samples the daemon keeps,
// so a gateway that stopped answering is no longer reported as 100% up.
func TestPerformanceMetricsReadsGatewayTelemetry(t *testing.T) {
	t.Parallel()
	repo := newPerformanceRepo(t)

	perf, err := repo.PerformanceMetrics(t.Context(), time.Now().Add(-24*time.Hour))
	require.NoError(t, err)

	assert.InDelta(t, 11.5, perf.AvgLatencyMs, 0.001, "mean of the four replies, 10..13 ms")
	assert.InDelta(t, 32.0, perf.AvgPacketLoss, 0.001, "mean of 0, 10, 20, 30 and 100%")
	assert.InDelta(t, 80.0, perf.UptimePercent, 0.001, "four of five samples got a reply")
	assert.InDelta(t, 82.5, perf.AvgBandwidthMbps, 0.001, "mean of (down+up)/2 over three tests")
}

func TestPerformanceMetricsWithoutSamples(t *testing.T) {
	t.Parallel()
	repo := newPerformanceRepo(t)

	perf, err := repo.PerformanceMetrics(t.Context(), time.Now().Add(time.Hour))
	require.NoError(t, err)

	assert.Equal(t, reporting.PerformanceMetrics{UptimePercent: 100}, perf)
}

// A report counts the devices heard in its period, each once, and what is still
// open on them, however long ago it was found.
func TestReportsCountTheDevicesHeardInThePeriod(t *testing.T) {
	t.Parallel()
	db, err := database.Open(dbtest.Path(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	// Behind UTC the same time written locally sorts before the stored one.
	now := time.Now().In(time.FixedZone("", -8*3600))
	const old, both, single = "CVE-2099-0001", "CVE-2099-0002", "CVE-2099-0003"
	add := func(mac, ip string, heard time.Time, cves ...string) {
		t.Helper()
		device := &database.Device{ID: mac, IPAddress: ip, MACAddress: mac, LastSeen: heard}
		require.NoError(t, db.Devices().UpsertByMAC(t.Context(), device))
		var findings []database.VulnerabilityFinding
		for _, cve := range cves {
			findings = append(findings, database.VulnerabilityFinding{CVEID: cve, Severity: "critical"})
		}
		require.NoError(t, db.Vulnerabilities().RecordScan(t.Context(), device.ID, findings, now.AddDate(-1, 0, 0)))
	}
	recent, before := now.AddDate(0, 0, -1), now.AddDate(0, 0, -7).Add(-time.Hour)
	add("02:00:00:00:00:01", "192.0.2.1", recent, both)
	add("", "192.0.2.1", recent, both, single)
	add("02:00:00:00:00:02", "192.0.2.2", recent)
	add("02:00:00:00:00:03", "192.0.2.3", before, old)
	add("", "192.0.2.3", recent, single)
	add("", "192.0.2.4", before, old)

	repo, since := database.NewReportMetricsRepository(db), now.AddDate(0, 0, -7)
	devices, err := repo.CountDevices(t.Context(), since)
	require.NoError(t, err)
	assert.Equal(t, 3, devices)
	counts, err := repo.VulnerabilitySeverityCounts(t.Context(), since)
	require.NoError(t, err)
	assert.Equal(t, map[string]int{"critical": 3}, counts)
	issues, err := repo.TopIssues(t.Context(), since)
	require.NoError(t, err)
	onDevices := map[string]int{}
	for _, issue := range issues {
		onDevices[issue.Description] = issue.Count
	}
	assert.Equal(t, map[string]int{both: 1, single: 2}, onDevices)

	all, err := repo.CountDevices(t.Context(), now.AddDate(-1, 0, 0))
	require.NoError(t, err)
	assert.Equal(t, 4, all)
}

func TestReportsCountASiteWithTheSameAddressAsAnother(t *testing.T) {
	t.Parallel()
	s := newMoveTest(t)
	s.scan(movedMAC, s.now.Add(-time.Hour), movedCVE)
	repo, since := database.NewReportMetricsRepository(s.db), s.now.AddDate(0, 0, -7)
	for _, tc := range []struct {
		network discovery.DeviceNetwork
		want    int
	}{{siteA(), 1}, {siteB(), 2}} {
		s.hear("", tc.network, s.now)
		s.scan("", s.now.Add(-time.Hour), movedCVE)
		devices, err := repo.CountDevices(t.Context(), since)
		require.NoError(t, err)
		assert.Equal(t, tc.want, devices)
		counts, err := repo.VulnerabilitySeverityCounts(t.Context(), since)
		require.NoError(t, err)
		assert.Equal(t, map[string]int{"critical": tc.want}, counts)
		issues, err := repo.TopIssues(t.Context(), since)
		require.NoError(t, err)
		require.Len(t, issues, 1)
		assert.Equal(t, tc.want, issues[0].Count)
	}
}
