package app_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/listener"
	"github.com/MustardSeedNetworks/seed/internal/polling/observation"
)

// TestRunDataRetentionScalesTheWindow pins the policy the maintenance loop
// applies: speed tests keep the operator's window, audit logs three times it, and
// Bluetooth devices five times it in days with a scan.
func TestRunDataRetentionScalesTheWindow(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := dbtest.Open(t)
	now := time.Now().UTC()
	ago := func(days int) string { return now.AddDate(0, 0, -days).Format(time.RFC3339) }

	for _, days := range []int{9, 11} {
		_, err := db.Exec(ctx,
			`INSERT INTO speedtest_results (interface_name, timestamp) VALUES ('eth0', ?)`, ago(days))
		require.NoError(t, err)
	}
	for _, days := range []int{29, 31} {
		_, err := db.Exec(ctx,
			`INSERT INTO audit_log (action, timestamp) VALUES ('login', ?)`, ago(days))
		require.NoError(t, err)
	}

	for _, days := range []int{49, 50} {
		_, err := db.Exec(ctx, `
			INSERT INTO bluetooth_devices (address, id, type, rssi, first_seen, last_seen, missed_days)
			VALUES (?1, ?1, 'ble', -60, ?2, ?2, ?1)`, days, ago(1000))
		require.NoError(t, err)
	}

	_, err := db.Exec(ctx, `
		INSERT INTO device_networks (id, prefix, gateway_mac) VALUES (1, '192.0.2.0/24', '02:00:00:00:00:AA');
		INSERT INTO devices (id, ip_address, first_seen, last_seen, network_id, missed_days)
		VALUES ('a', '192.0.2.1', '2025-01-01T00:00:00Z', '2025-01-01T00:00:00Z', 1, 89),
		       ('b', '192.0.2.2', '2025-01-01T00:00:00Z', '2025-01-01T00:00:00Z', 1, 90)`)
	require.NoError(t, err)

	result, err := app.RunDataRetention(ctx, app.NewPersistence(db), 10, 0)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.BluetoothDevicesDeleted)
	require.Equal(t, int64(1), result.DevicesDeleted)
	require.Equal(t, int64(1), result.SpeedTestsDeleted)
	require.Equal(t, int64(1), result.AuditLogsDeleted)

	var speedTests, auditLogs int
	require.NoError(t, db.QueryRow(ctx, `SELECT COUNT(*) FROM speedtest_results`).Scan(&speedTests))
	require.NoError(t, db.QueryRow(ctx, `SELECT COUNT(*) FROM audit_log WHERE action = 'login'`).Scan(&auditLogs))
	require.Equal(t, 1, speedTests)
	require.Equal(t, 1, auditLogs)
}

func TestADeviceStaysForFiveTimesTheRetentionButAtLeast90ScanDays(t *testing.T) {
	t.Parallel()
	for retentionDays, goes := range map[int]int{0: 0, 1: 90, 18: 90, 19: 95, 90: 450} {
		db := dbtest.Open(t)
		_, err := db.Exec(t.Context(),
			`INSERT INTO device_networks (id, prefix, gateway_mac) VALUES (1, '192.0.2.0/24', '02:00:00:00:00:AA')`)
		require.NoError(t, err)
		for _, days := range []int{89, 90, 94, 95, 449, 450} {
			_, err = db.Exec(t.Context(), `
				INSERT INTO devices (id, ip_address, first_seen, last_seen, network_id, missed_days)
				VALUES (?1, '192.0.2.1', '2025-01-01T00:00:00Z', '2025-01-01T00:00:00Z', 1, ?1)`, days)
			require.NoError(t, err)
		}
		_, err = app.RunDataRetention(t.Context(), app.NewPersistence(db), retentionDays, 0)
		require.NoError(t, err)
		var most int
		require.NoError(t, db.QueryRow(t.Context(), `SELECT MAX(missed_days) FROM devices`).Scan(&most))
		want := map[int]int{0: 450, 90: 89, 95: 94, 450: 449}[goes]
		require.Equal(t, want, most, "retention_days %d", retentionDays)
	}
}

// A device had an IPv4 address once and uses only IPv6 now. The shortest retention does
// not delete it while the scans hear it, and does when it has really gone.
func TestTheShortestRetentionKeepsADeviceThatIsThere(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	const mac = "02:00:00:00:00:0B"
	network := discovery.DeviceNetwork{Prefix: "192.0.2.0/24", GatewayMAC: "02:00:00:00:00:AA"}
	now := time.Now().AddDate(0, 0, -200)
	var gone []string
	scan := func(hearing *discovery.Hearing) int {
		now = now.AddDate(0, 0, 1)
		sweep := database.DeviceSweep{At: now, Covered: []discovery.DeviceNetwork{network}, LinkLocalGone: gone}
		if hearing != nil {
			sweep.Devices = []database.SweptDevice{
				{
					Heard:   true,
					Hearing: *hearing,
					Device: database.Device{
						ID:         mac,
						IPAddress:  "192.0.2.9",
						MACAddress: mac,
						FirstSeen:  now,
						LastSeen:   now,
						Place:      discovery.Place{Network: network},
					},
				},
			}
		}
		require.NoError(t, db.Devices().RecordSweep(t.Context(), sweep))
		_, err := app.RunDataRetention(t.Context(), app.NewPersistence(db), 1, 0)
		require.NoError(t, err)
		var left int
		require.NoError(t, db.QueryRow(t.Context(), `SELECT COUNT(*) FROM devices`).Scan(&left))
		return left
	}
	require.Equal(t, 1, scan(&discovery.Hearing{}))
	for range 30 {
		require.Equal(t, 1, scan(&discovery.Hearing{IPv6Only: true, IPv6: []string{"fe80::b"}}))
	}
	var missed int
	require.NoError(t, db.QueryRow(t.Context(), `SELECT missed_days FROM devices`).Scan(&missed))
	require.Zero(t, missed)

	require.Equal(t, 1, scan(nil), "nothing shows that it has gone")
	gone = []string{mac}
	for day := range 90 {
		require.Equal(t, 1-(day+1)/90, scan(nil), "day %d of its silence", day+1)
	}
	var addresses int
	require.NoError(t, db.QueryRow(t.Context(), `SELECT COUNT(*) FROM device_ipv6_addresses`).Scan(&addresses))
	require.Zero(t, addresses)
}

// TestRunDataRetentionPurgesRawIngest pins that the raw ingest tables age out
// (#3009): every SNMP poll and every syslog message or trap writes a row, so
// without a purge both tables grow without bound. Listener events keep the
// operator's window; SNMP observations keep a fixed two days (D-SEED-160).
func TestRunDataRetentionPurgesRawIngest(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := dbtest.Open(t)
	now := time.Now().UTC()

	for _, days := range []int{1, 3} {
		require.NoError(t, db.SNMPObservations().Insert(ctx, &observation.SNMPObservation{
			TargetID: "sw1", Kind: "if_table", ObservedAt: now.AddDate(0, 0, -days), PayloadJSON: "{}",
		}))
	}
	for _, days := range []int{9, 11} {
		require.NoError(t, db.ListenerEvents().Insert(ctx, &listener.EventRecord{
			Kind: "syslog", SourceAddr: "192.0.2.1", ObservedAt: now.AddDate(0, 0, -days), PayloadJSON: "{}",
		}))
	}

	result, err := app.RunDataRetention(ctx, app.NewPersistence(db), 10, 0)
	require.NoError(t, err)
	require.Equal(t, int64(1), result.SNMPObservationsDeleted)
	require.Equal(t, int64(1), result.ListenerEventsDeleted)

	var observations, events int
	require.NoError(t, db.QueryRow(ctx, `SELECT COUNT(*) FROM snmp_observations`).Scan(&observations))
	require.NoError(t, db.QueryRow(ctx, `SELECT COUNT(*) FROM listener_events`).Scan(&events))
	require.Equal(t, 1, observations)
	require.Equal(t, 1, events)
}

// TestSNMPObservationsStopGrowing is the D-SEED-160 growth test: seed.db on
// a 90-device lab probe reached 13 GB under the default 90-day window, much
// of it observation snapshots nothing reads. A month of hourly polling must
// leave only two days of rows, and a second month must reuse the pages the
// first one freed instead of growing the file.
func TestSNMPObservationsStopGrowing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := dbtest.Open(t)
	persist := app.NewPersistence(db)
	targets := []string{"sw1", "sw2", "sw3"}
	payload := `{"rows":"` + strings.Repeat("x", 3000) + `"}`

	pollAMonth := func() {
		now := time.Now().UTC()
		for hour := range 30 * 24 {
			for _, target := range targets {
				require.NoError(t, db.SNMPObservations().Insert(ctx, &observation.SNMPObservation{
					TargetID: target, Kind: "if_table",
					ObservedAt: now.Add(-time.Duration(hour) * time.Hour), PayloadJSON: payload,
				}))
			}
		}
		_, err := app.RunDataRetention(ctx, persist, 90, 0)
		require.NoError(t, err)
	}
	pageCount := func() int {
		var n int
		require.NoError(t, db.QueryRow(ctx, `PRAGMA page_count`).Scan(&n))
		return n
	}

	pollAMonth()
	var rows int
	require.NoError(t, db.QueryRow(ctx, `SELECT COUNT(*) FROM snmp_observations`).Scan(&rows))
	require.LessOrEqual(t, rows, len(targets)*(2*24+1), "two days of hourly snapshots")
	firstMonth := pageCount()

	pollAMonth()
	require.LessOrEqual(t, pageCount(), firstMonth+firstMonth/10, "the second month reused freed pages")
}

func TestCheckDataDisk(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	d, err := app.CheckDataDisk(t.Context(), app.NewPersistence(db))
	require.NoError(t, err)
	require.Equal(t, filepath.Dir(db.Path()), d.Dir)
	require.Positive(t, d.Total)
	require.Positive(t, d.DBBytes)
}

func TestReadDeviceRetention(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	persist := app.NewPersistence(db)
	now := time.Now()
	for id, days := range map[string]int{"a": 99, "b": 101} {
		_, err := db.Exec(t.Context(), `
			INSERT OR IGNORE INTO device_networks (id, prefix, gateway_mac) VALUES (1, '192.0.2.0/24', '02:00:00:00:00:AA');
			INSERT INTO devices (id, ip_address, first_seen, last_seen, network_id) VALUES (?1, '192.0.2.1', ?2, ?2, 1)`,
			id, now.AddDate(0, 0, -days).UTC().Format(time.RFC3339))
		require.NoError(t, err)
	}
	got, err := app.ReadDeviceRetention(t.Context(), persist, 20, now)
	require.NoError(t, err)
	require.Equal(t, 100, got.ScanDays)
	require.Equal(t, 1, got.NetworkNotScanned)

	got, err = app.ReadDeviceRetention(t.Context(), persist, 1, now)
	require.NoError(t, err)
	require.Equal(t, 90, got.ScanDays, "as in the clean-up")

	got, err = app.ReadDeviceRetention(t.Context(), persist, 0, now)
	require.NoError(t, err)
	require.Zero(t, got, "everything is kept, so there is nothing to say about it")
}
