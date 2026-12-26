package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// TestLogWriterPersistsEntries pins what the log broadcaster's database writer
// stores: every field of a single entry and of a batch, metadata as JSON, and an
// empty batch as a no-op.
func TestLogWriterPersistsEntries(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := dbtest.Open(t)
	w := app.NewLogWriter(app.NewPersistence(db))
	ts := time.Date(2026, 10, 8, 2, 30, 0, 0, time.UTC)

	require.NoError(t, w.WriteLog(ctx, &logging.LogEntry{
		Timestamp: ts, Level: "warn", Layer: "backend", Message: "single",
		Component: "probe", RequestID: "req-1", SessionID: "sess-1", DurationMs: 42,
		Metadata: map[string]any{"iface": "eth0"}, Stack: "trace",
	}))
	require.NoError(t, w.WriteBatch(ctx, nil))
	require.NoError(t, w.WriteBatch(ctx, []*logging.LogEntry{
		{Timestamp: ts.Add(time.Second), Level: "info", Layer: "backend", Message: "batch-1"},
		{Timestamp: ts.Add(2 * time.Second), Level: "error", Layer: "frontend", Message: "batch-2"},
	}))

	got, err := db.Logs().List(ctx, database.LogListOptions{Limit: 10})
	require.NoError(t, err)
	require.Len(t, got, 3)
	byMsg := map[string]*database.LogEntry{}
	for _, e := range got {
		byMsg[e.Message] = e
	}
	single := byMsg["single"]
	require.NotNil(t, single)
	require.True(t, single.Timestamp.Equal(ts))
	require.Equal(t, "warn", single.Level)
	require.Equal(t, "backend", single.Layer)
	require.Equal(t, "probe", single.Component)
	require.Equal(t, "req-1", single.RequestID)
	require.Equal(t, "sess-1", single.SessionID)
	require.Equal(t, int64(42), single.DurationMs)
	require.JSONEq(t, `{"iface":"eth0"}`, single.Metadata)
	require.Equal(t, "trace", single.Stack)
	require.Equal(t, "error", byMsg["batch-2"].Level)
	require.Empty(t, byMsg["batch-1"].Metadata)
}

func persistDevices(ctx context.Context, w discovery.DBDeviceWriter, devices []*discovery.DiscoveredDevice) error {
	return w.PersistSweep(ctx, discovery.DeviceSweep{Devices: devices})
}

// TestDeviceWriterKeysOnMAC pins what discovery's database writer stores: one
// row per device, its MAC as the id, refreshed in place when the next sweep
// finds it again, including at a new address (seed#3210).
func TestDeviceWriterKeysOnMAC(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := dbtest.Open(t)
	w := app.NewDeviceWriter(app.NewPersistence(db))
	seen := time.Date(2026, 10, 8, 2, 30, 0, 0, time.UTC)
	const mac = "02:00:00:00:00:05"

	require.NoError(t, w.PersistSweep(ctx, discovery.DeviceSweep{}))
	require.NoError(t, persistDevices(ctx, w, []*discovery.DiscoveredDevice{{
		IP: "10.0.0.5", MAC: mac, Hostname: "printer",
		Vendor: "HP", OSGuess: "embedded", LastSeen: seen,
	}}))
	first, err := db.Devices().GetByIP(ctx, "10.0.0.5")
	require.NoError(t, err)

	require.NoError(t, persistDevices(ctx, w, []*discovery.DiscoveredDevice{{
		IP: "10.0.0.5", MAC: mac, Hostname: "printer-2",
		Vendor: "HP", OSGuess: "embedded", LastSeen: seen.Add(time.Minute),
	}}))
	got, err := db.Devices().GetByIP(ctx, "10.0.0.5")
	require.NoError(t, err)
	require.Equal(t, mac, got.ID)
	require.Equal(t, mac, got.MACAddress)
	require.Equal(t, "printer-2", got.Hostname)
	require.Equal(t, "HP", got.Vendor)
	require.Equal(t, "embedded", got.DeviceType)
	require.True(t, got.LastSeen.Equal(seen.Add(time.Minute)))

	require.NoError(t, persistDevices(ctx, w, []*discovery.DiscoveredDevice{{
		IP: "10.0.0.6", MAC: mac, Hostname: "printer-2",
		Vendor: "HP", OSGuess: "embedded", LastSeen: seen.Add(2 * time.Minute),
	}}))
	moved, err := db.Devices().GetByIP(ctx, "10.0.0.6")
	require.NoError(t, err)
	require.Equal(t, mac, moved.ID)
	require.True(t, moved.FirstSeen.Equal(first.FirstSeen))
	var n int
	require.NoError(t, db.QueryRow(ctx, "SELECT COUNT(*) FROM devices").Scan(&n))
	require.Equal(t, 1, n)

	// A later sweep still has the device in memory, but did not hear it.
	require.NoError(t, persistDevices(ctx, w, []*discovery.DiscoveredDevice{{
		IP: "10.0.0.6", MAC: mac, LastSeen: seen.Add(2 * time.Minute),
	}}))
	gone, err := db.Devices().GetByIP(ctx, "10.0.0.6")
	require.NoError(t, err)
	require.True(t, gone.LastSeen.Equal(seen.Add(2*time.Minute)))
}

// A vulnerability scan saves the device it checked. That is not hearing it.
func TestAVulnerabilityScanDoesNotHearTheDevice(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	persistence := app.NewPersistence(db)
	device := &discovery.DiscoveredDevice{IP: "10.0.0.5", MAC: "02:00:00:00:00:05"}
	heard := time.Now().Add(-time.Hour).Truncate(time.Second)
	for name, at := range map[string]time.Time{"no time": {}, "older copy": heard.Add(-time.Hour)} {
		device.LastSeen = heard
		require.NoError(t, persistDevices(
			t.Context(), app.NewDeviceWriter(persistence), []*discovery.DiscoveredDevice{device}))
		device.LastSeen = at
		require.NoError(t, app.NewVulnStore(persistence).SaveScan(
			t.Context(), device, &discovery.DeviceVulnerabilities{ScanTime: time.Now()}))
		got, err := db.Devices().GetByIP(t.Context(), device.IP)
		require.NoError(t, err)
		require.True(t, got.LastSeen.Equal(heard), name)
	}
}

// The address has a record in some network, and the last sweep missed the gateway.
func TestAVulnerabilityScanSaysThatTheNetworkIsUnknown(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	persistence := app.NewPersistence(db)
	network := discovery.DeviceNetwork{Prefix: "198.51.100.0/24", GatewayMAC: "02:00:00:00:00:AA"}
	device := &discovery.DiscoveredDevice{
		IP: "198.51.100.7", LastSeen: time.Now(), Place: discovery.Place{Network: network},
	}
	scan := func() error {
		return app.NewVulnStore(persistence).SaveScan(t.Context(), device, &discovery.DeviceVulnerabilities{
			ScanTime:        time.Now(),
			Vulnerabilities: []discovery.Vulnerability{{CVEID: "CVE-2099-0001", Severity: "HIGH"}},
		})
	}
	require.NoError(t, scan())
	device.Place = discovery.Place{Missed: true}
	require.ErrorIs(t, scan(), database.ErrNetworkUnknown)
	device.Place = discovery.Place{Network: network}
	require.NoError(t, scan())
	var devices int
	require.NoError(t, db.QueryRow(t.Context(), `SELECT COUNT(*) FROM devices`).Scan(&devices))
	require.Equal(t, 1, devices)
}

// TestDeviceWriterFlushSurvivesOneFailure: a device the store rejects is
// reported, and the devices after it in the same flush are still written.
func TestDeviceWriterFlushSurvivesOneFailure(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db := dbtest.Open(t)
	w := app.NewDeviceWriter(app.NewPersistence(db))

	_, err := db.Exec(ctx, `CREATE TRIGGER refuse BEFORE INSERT ON devices
		WHEN NEW.ip_address = '10.0.0.8' BEGIN SELECT RAISE(ABORT, 'refused'); END`)
	require.NoError(t, err)

	err = persistDevices(ctx, w, []*discovery.DiscoveredDevice{
		{IP: "10.0.0.8", MAC: "02:00:00:00:00:07"},
		{IP: "10.0.0.9", MAC: "02:00:00:00:00:09"},
	})
	require.ErrorContains(t, err, "persisting device 10.0.0.8")
	got, getErr := db.Devices().GetByIP(ctx, "10.0.0.9")
	require.NoError(t, getErr)
	require.Equal(t, "02:00:00:00:00:09", got.MACAddress)
}

// A scan that began before the clean-up has an old copy of the device.
func TestAVulnerabilityScanDoesNotBringADeletedDeviceBack(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	store := app.NewVulnStore(app.NewPersistence(db))
	result := &discovery.DeviceVulnerabilities{
		ScanTime: time.Now(), Vulnerabilities: []discovery.Vulnerability{{CVEID: "CVE-2025-1", Severity: "HIGH"}},
	}
	count := func(table string) int {
		var n int
		require.NoError(t, db.QueryRow(t.Context(), "SELECT COUNT(*) FROM "+table).Scan(&n))
		return n
	}
	for _, mac := range []string{"02:00:00:00:00:07", ""} {
		device := &discovery.DiscoveredDevice{IP: "192.0.2.7", MAC: mac, LastSeen: time.Now().Add(-48 * time.Hour)}
		require.NoError(t, store.SaveScan(t.Context(), device, result))
		require.Zero(t, count("devices"))

		require.NoError(t, app.NewDeviceWriter(app.NewPersistence(db)).PersistSweep(t.Context(), discovery.DeviceSweep{
			Devices: []*discovery.DiscoveredDevice{device},
			Heard:   map[*discovery.DiscoveredDevice]discovery.Hearing{device: {}},
		}))
		require.NoError(t, store.SaveScan(t.Context(), device, result))
		require.Equal(t, 1, count("device_vulnerabilities"), "it is stored, however long it has been silent")
		_, err := db.Exec(t.Context(), "DELETE FROM devices")
		require.NoError(t, err)

		device.LastSeen = time.Now().Add(-time.Hour)
		require.NoError(t, store.SaveScan(t.Context(), device, result))
		require.Equal(t, 1, count("device_vulnerabilities"), "a new device is stored with its scan")
		_, err = db.Exec(t.Context(), "DELETE FROM devices")
		require.NoError(t, err)
	}
}

// Behind a router only the address of a device is known, and another site can have the same.
func TestAnOldScanTellsTheSitesApart(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	store := app.NewVulnStore(app.NewPersistence(db))
	here := discovery.Place{Network: discovery.DeviceNetwork{
		Prefix: "198.51.100.0/24", GatewayMAC: "02:00:00:00:00:AA",
	}}
	elsewhere := discovery.Place{Network: discovery.DeviceNetwork{
		Prefix: "198.51.100.0/24", GatewayMAC: "02:00:00:00:00:BB",
	}}
	scan := func(place discovery.Place, heard time.Time) error {
		return store.SaveScan(t.Context(),
			&discovery.DiscoveredDevice{IP: "198.51.100.7", LastSeen: heard, Place: place},
			&discovery.DeviceVulnerabilities{
				ScanTime:        time.Now(),
				Vulnerabilities: []discovery.Vulnerability{{CVEID: "CVE-2099-0001", Severity: "HIGH"}},
			})
	}
	count := func(table string) int {
		var n int
		require.NoError(t, db.QueryRow(t.Context(), "SELECT COUNT(*) FROM "+table).Scan(&n))
		return n
	}
	old := time.Now().Add(-48 * time.Hour)
	require.NoError(t, scan(elsewhere, time.Now()))

	require.NoError(t, scan(here, old))
	require.Equal(t, 1, count("devices"), "the device here was deleted, the other one is not it")
	require.Equal(t, 1, count("device_networks"))
	require.ErrorIs(t, scan(discovery.Place{Missed: true}, old), database.ErrNetworkUnknown)

	require.NoError(t, scan(here, time.Now()))
	_, err := db.Exec(t.Context(), "DELETE FROM device_vulnerabilities")
	require.NoError(t, err)
	require.NoError(t, scan(here, old))
	require.Equal(t, 2, count("devices"))
	require.Equal(t, 1, count("device_vulnerabilities"), "it is stored, however long it has been silent")
}

func TestStoredAddresses(t *testing.T) {
	t.Parallel()
	db := dbtest.Open(t)
	w := app.NewDeviceWriter(app.NewPersistence(db))
	none, err := w.StoredAddresses(t.Context())
	require.NoError(t, err)
	require.Empty(t, none)
	named := &discovery.DiscoveredDevice{IP: "192.0.2.1", MAC: "02:00:00:00:00:01", LastSeen: time.Now()}
	unnamed := &discovery.DiscoveredDevice{IP: "192.0.2.2", LastSeen: time.Now()}
	require.NoError(t, w.PersistSweep(t.Context(), discovery.DeviceSweep{
		Devices: []*discovery.DiscoveredDevice{named, unnamed},
		Heard:   map[*discovery.DiscoveredDevice]discovery.Hearing{named: {}, unnamed: {}},
	}))
	got, err := w.StoredAddresses(t.Context())
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"192.0.2.1", "192.0.2.2"}, got)
}
