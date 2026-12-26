package api

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/discovery/vuln"
	"github.com/MustardSeedNetworks/seed/internal/reporting"
	"github.com/MustardSeedNetworks/seed/internal/security/vulntriage"
)

// cveFixture is a local CVE database with one critical kernel CVE, matched by
// a device whose vendor is "Linux" and whose OS guess is "Linux 5.4".
const cveFixture = `{
  "version": "1",
  "cves": [{
    "id": "CVE-2099-0001",
    "description": "Kernel use-after-free in the fixture driver",
    "severity": "CRITICAL",
    "cvssScore": 9.8,
    "vendor": "linux",
    "product": "linux-kernel",
    "versions": ["5.4"]
  }]
}`

func newStoredVulnScanner(t *testing.T, db *database.DB) *vuln.VulnerabilityScanner {
	t.Helper()
	cvePath := filepath.Join(t.TempDir(), "cves.json")
	require.NoError(t, os.WriteFile(cvePath, []byte(cveFixture), 0o600))
	scanner, err := vuln.NewVulnerabilityScanner(&vuln.VulnerabilityScannerConfig{
		Enabled:           true,
		CVEDatabase:       "local",
		LocalDBPath:       cvePath,
		SeverityThreshold: "low",
	})
	require.NoError(t, err)
	scanner.SetStore(app.NewVulnStore(app.NewPersistence(db)))
	return scanner
}

// TestVulnFindingsSurviveRestartIntoReports is D-SEED-77's acceptance (#2628):
// findings from a scan reach report aggregation and the export after the
// daemon's database is closed and reopened.
func TestVulnFindingsSurviveRestartIntoReports(t *testing.T) {
	ctx := context.Background()
	dbPath := dbtest.Path(t)

	db, err := database.Open(dbPath)
	require.NoError(t, err)
	scanner := newStoredVulnScanner(t, db)
	device := &discovery.DiscoveredDevice{
		IP: "10.20.30.40", MAC: "02:00:00:00:00:01", Vendor: "Linux",
		OSGuess: "Linux 5.4", LastSeen: time.Now(),
	}
	result, err := scanner.ScanDevice(ctx, device)
	require.NoError(t, err)
	require.Len(t, result.Vulnerabilities, 1)
	require.NoError(t, db.Close())

	db, err = database.Open(dbPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	data, err := reporting.NewAggregatorService(config.DefaultConfig(), database.NewReportMetricsRepository(db)).
		Aggregate(ctx, reporting.PeriodWeekly, "", "")
	require.NoError(t, err)
	require.Equal(t, 1, data.VulnCount.Critical)
	require.Equal(t, 1, data.VulnCount.Total)
	require.Len(t, data.TopIssues, 1)
	require.Equal(t, "Kernel use-after-free in the fixture driver", data.TopIssues[0].Description)

	findings, err := db.Vulnerabilities().ListFindings(ctx, vulntriage.ListOptions{})
	require.NoError(t, err)
	require.Len(t, findings, 1)
	require.Equal(t, "CVE-2099-0001", findings[0].CVEID)
	require.Equal(t, device.IP, findings[0].DeviceIP)
}

// TestVulnRescanResolvesAndReopens covers the pass-to-pass lifecycle: a CVE a
// later pass no longer reports leaves the report, and returns when reported
// again.
func TestVulnRescanResolvesAndReopens(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(dbtest.Path(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	scanner := newStoredVulnScanner(t, db)
	metrics := database.NewReportMetricsRepository(db)
	openCount := func() int {
		counts, countErr := metrics.VulnerabilitySeverityCounts(ctx, time.Now().Add(-time.Hour))
		require.NoError(t, countErr)
		return counts["critical"]
	}
	device := &discovery.DiscoveredDevice{
		IP: "10.20.30.41", MAC: "02:00:00:00:00:02", Vendor: "Linux", OSGuess: "Linux 5.4",
	}

	_, err = scanner.ScanDevice(ctx, device)
	require.NoError(t, err)
	require.Equal(t, 1, openCount())

	device.OSGuess = "Linux 6.1" // patched past the fixture CVE's 5.4
	_, err = scanner.ScanDevice(ctx, device)
	require.NoError(t, err)
	require.Equal(t, 0, openCount())

	device.OSGuess = "Linux 5.4"
	_, err = scanner.ScanDevice(ctx, device)
	require.NoError(t, err)
	require.Equal(t, 1, openCount())
}

// TestVulnFindingsFollowRenumberedDevice: a device rescanned at a new address
// keeps one finding under its MAC-keyed row, reported at the new address
// (seed#3210).
func TestVulnFindingsFollowRenumberedDevice(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(dbtest.Path(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	scanner := newStoredVulnScanner(t, db)
	device := &discovery.DiscoveredDevice{
		IP: "10.20.30.42", MAC: "02:00:00:00:00:03", Vendor: "Linux", OSGuess: "Linux 5.4",
	}
	_, err = scanner.ScanDevice(ctx, device)
	require.NoError(t, err)

	device.IP = "10.20.30.43"
	_, err = scanner.ScanDevice(ctx, device)
	require.NoError(t, err)

	findings, err := db.Vulnerabilities().ListFindings(ctx, vulntriage.ListOptions{})
	require.NoError(t, err)
	require.Len(t, findings, 1)
	require.Equal(t, device.IP, findings[0].DeviceIP)
}

// TestAScanThatCouldNotCheckMovesNothing: the findings of a device's record without
// a MAC address go to the one with it only after a scan that looked.
func TestAScanThatCouldNotCheckMovesNothing(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	scanner := newStoredVulnScanner(t, db)
	network := discovery.DeviceNetwork{Prefix: "10.20.30.0/24", GatewayMAC: "02:00:00:00:00:AA"}
	heard := time.Now()
	sweep := database.DeviceSweep{At: heard}
	for _, mac := range []string{"", "02:00:00:00:00:04"} {
		sweep.Devices = append(sweep.Devices, database.SweptDevice{
			Heard: true,
			Device: database.Device{
				ID:         mac,
				MACAddress: mac,
				IPAddress:  "10.20.30.44",
				LastSeen:   heard,
				Place:      discovery.Place{Network: network},
			},
		})
	}
	require.NoError(t, db.Devices().RecordSweep(t.Context(), sweep))
	require.NoError(t, db.Vulnerabilities().RecordScan(t.Context(), sweep.Devices[0].Device.ID,
		[]database.VulnerabilityFinding{{CVEID: "CVE-2099-0001", Severity: "critical"}}, heard.Add(-time.Hour)))
	movedTo := func() string {
		t.Helper()
		findings, err := db.Vulnerabilities().ListFindings(t.Context(), vulntriage.ListOptions{})
		require.NoError(t, err)
		for _, f := range findings {
			if f.DeviceID == sweep.Devices[0].Device.ID {
				return f.MovedTo
			}
		}
		require.FailNow(t, "the finding is gone")
		return ""
	}

	device := &discovery.DiscoveredDevice{
		IP: "10.20.30.44", MAC: "02:00:00:00:00:04", Vendor: "Linux", OSGuess: "Linux", LastSeen: heard,
	}
	result, err := scanner.ScanDevice(t.Context(), device)
	require.NoError(t, err)
	require.NotEmpty(t, result.Error, "no version")
	require.Empty(t, movedTo())

	device.OSGuess = "Linux 5.4"
	failing, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = scanner.ScanDevice(failing, device)
	require.Error(t, err, "the CVE source did not answer")
	require.Empty(t, movedTo())

	_, err = scanner.ScanDevice(t.Context(), device)
	require.NoError(t, err)
	require.Equal(t, device.MAC, movedTo())
}
