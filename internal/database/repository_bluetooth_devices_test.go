package database_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
)

// TestBluetoothDevicesPersistAcrossScans is P-E3's acceptance at the store: a
// device heard again keeps the id and first-seen time of its first scan and
// the name an earlier scan heard, and takes this scan's signal.
func TestBluetoothDevicesPersistAcrossScans(t *testing.T) {
	db, cleanup := testDB(t)
	defer cleanup()
	ctx := context.Background()
	repo := db.BluetoothDevices()

	first := time.Date(2026, 10, 16, 9, 0, 0, 0, time.UTC)
	scan := func(id string, at time.Time, name string, rssi int) []discovery.BluetoothDevice {
		return []discovery.BluetoothDevice{{
			ID: id, Address: "74:DA:CF:00:00:01", AddressType: discovery.BluetoothAddressPublic,
			Name: name, Vendor: "Sensor Co", Type: discovery.BluetoothTypeBLE,
			DeviceClass: discovery.BluetoothClassHealth, ManufacturerID: 0x004C,
			RSSI: rssi, TxPower: 8, FirstSeen: at, LastSeen: at,
		}}
	}
	require.NoError(t, repo.RememberBluetoothDevices(ctx, scan("id-1", first, "Sensor 12", -74), first))

	later := first.Add(time.Hour)
	again := scan("id-2", later, "", -60)
	require.NoError(t, repo.RememberBluetoothDevices(ctx, again, later))
	require.Equal(t, "id-1", again[0].ID)
	require.True(t, again[0].FirstSeen.Equal(first), "first seen = %v, want %v", again[0].FirstSeen, first)

	var (
		count            int
		name, lastSeen   string
		rssi, manufactID int
	)
	require.NoError(t, db.QueryRow(ctx, `SELECT COUNT(*), name, rssi, manufacturer_id, last_seen
		FROM bluetooth_devices`).Scan(&count, &name, &rssi, &manufactID, &lastSeen))
	require.Equal(t, []any{1, "Sensor 12", -60, 0x004C, "2026-10-16T10:00:00.000Z"},
		[]any{count, name, rssi, manufactID, lastSeen})
	require.NoError(t, repo.RememberBluetoothDevices(ctx, nil, later))
}

// bluetoothScan stores a scan at at that heard the devices with these last
// address bytes.
func bluetoothScan(t *testing.T, db *database.DB, at time.Time, heard ...string) {
	t.Helper()
	devices := make([]discovery.BluetoothDevice, 0, len(heard))
	for _, h := range heard {
		devices = append(devices, discovery.BluetoothDevice{
			ID: h, Address: "74:DA:CF:00:00:" + h, Type: discovery.BluetoothTypeBLE, FirstSeen: at, LastSeen: at,
		})
	}
	require.NoError(t, db.BluetoothDevices().RememberBluetoothDevices(t.Context(), devices, at))
}

// bluetoothCleanup runs a cleanup and returns the IDs left.
func bluetoothCleanup(t *testing.T, db *database.DB, days int) string {
	t.Helper()
	_, err := db.RunCleanup(t.Context(), database.RetentionPolicy{BluetoothMissedDays: days})
	require.NoError(t, err)
	var left string
	require.NoError(t, db.QueryRow(t.Context(),
		`SELECT COALESCE(group_concat(id), '') FROM (SELECT id FROM bluetooth_devices ORDER BY id)`).Scan(&left))
	return left
}

// A device goes when Seed has scanned on enough days without hearing it. The
// calendar alone deletes nothing (D-SEED-327).
func TestBluetoothDevicesGoAfterMissedScanDays(t *testing.T) {
	const period = 3
	start := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	on := func(day int) time.Time { return start.AddDate(0, 0, day) }

	t.Run("on the last day of the period, with an audit entry", func(t *testing.T) {
		db, cleanup := testDB(t)
		defer cleanup()
		bluetoothScan(t, db, on(0), "01", "02")
		for day := 1; day < period; day++ {
			bluetoothScan(t, db, on(day), "01")
			bluetoothScan(t, db, on(day).Add(time.Hour), "01") // a day counts once
		}
		require.Equal(t, "01,02", bluetoothCleanup(t, db, period))
		bluetoothScan(t, db, on(period), "01")
		require.Equal(t, "01,02", bluetoothCleanup(t, db, 0), "0 keeps every device")
		require.Equal(t, "01", bluetoothCleanup(t, db, period))
		require.Equal(t, "01", bluetoothCleanup(t, db, period))
		var entries int
		var value string
		require.NoError(t, db.QueryRow(t.Context(), `SELECT COUNT(*), MAX(new_value_json) FROM audit_log
			WHERE action = 'bluetooth.devices.expired'`).Scan(&entries, &value))
		require.Equal(t, 1, entries)
		require.JSONEq(t, `{"deleted":1,"scanDaysNotHeard":3}`, value)
	})

	t.Run("not after years without a scan", func(t *testing.T) {
		db, cleanup := testDB(t)
		defer cleanup()
		bluetoothScan(t, db, start.AddDate(-5, 0, 0), "01", "02")
		require.Equal(t, "01,02", bluetoothCleanup(t, db, period))
		bluetoothScan(t, db, on(0), "03")
		require.Equal(t, "01,02,03", bluetoothCleanup(t, db, period), "five years count as one missed day")
	})

	t.Run("a clock that was far ahead costs one day", func(t *testing.T) {
		db, cleanup := testDB(t)
		defer cleanup()
		bluetoothScan(t, db, on(0), "01", "02")
		bluetoothScan(t, db, start.AddDate(73, 0, 0), "01")
		bluetoothScan(t, db, on(1), "01")
		require.Equal(t, "01,02", bluetoothCleanup(t, db, period))
		bluetoothScan(t, db, on(2), "01")
		require.Equal(t, "01", bluetoothCleanup(t, db, period), "the count goes on")
	})

	t.Run("a clock that goes back and forth costs one day", func(t *testing.T) {
		db, cleanup := testDB(t)
		defer cleanup()
		bluetoothScan(t, db, on(0), "01", "02")
		for range 10 {
			bluetoothScan(t, db, start.AddDate(-56, 0, 0), "01")
			bluetoothScan(t, db, on(1), "01")
		}
		require.Equal(t, "01,02", bluetoothCleanup(t, db, period))
		require.Equal(t, "01", bluetoothCleanup(t, db, period-1))
	})

	t.Run("scans around midnight stored in the wrong order", func(t *testing.T) {
		db, cleanup := testDB(t)
		defer cleanup()
		bluetoothScan(t, db, on(0), "01", "02")
		for _, day := range []int{2, 1, 2, 1} {
			bluetoothScan(t, db, on(day), "01")
		}
		require.Equal(t, "01,02", bluetoothCleanup(t, db, period))
		require.Equal(t, "01", bluetoothCleanup(t, db, period-1))
	})

	t.Run("an older Seed that heard it starts the count again", func(t *testing.T) {
		db, cleanup := testDB(t)
		defer cleanup()
		bluetoothScan(t, db, on(0), "01", "02")
		for day := 1; day < period; day++ {
			bluetoothScan(t, db, on(day), "01")
		}
		// As 0.308.0 stores a scan, which knows of no missed days.
		_, err := db.Exec(t.Context(), `INSERT INTO bluetooth_devices (address, id, type, rssi, first_seen, last_seen)
			VALUES ('74:DA:CF:00:00:02', 'x', 'ble', -60, ?1, ?1)
			ON CONFLICT (address) DO UPDATE SET rssi = excluded.rssi, last_seen = excluded.last_seen
			RETURNING id, first_seen`, on(period).Format(time.RFC3339Nano))
		require.NoError(t, err)
		bluetoothScan(t, db, on(period+1), "01")
		require.Equal(t, "01,02", bluetoothCleanup(t, db, period))
	})

	t.Run("hearing it starts the count again", func(t *testing.T) {
		db, cleanup := testDB(t)
		defer cleanup()
		bluetoothScan(t, db, on(0), "01", "02")
		bluetoothScan(t, db, on(1), "01")
		bluetoothScan(t, db, on(2), "01")
		bluetoothScan(t, db, on(2).Add(time.Hour), "02")
		bluetoothScan(t, db, on(2).Add(2*time.Hour), "01")
		bluetoothScan(t, db, on(3), "01")
		bluetoothScan(t, db, on(4), "01")
		require.Equal(t, "01,02", bluetoothCleanup(t, db, period))
	})

	t.Run("a scan that heard nothing does not count", func(t *testing.T) {
		db, cleanup := testDB(t)
		defer cleanup()
		bluetoothScan(t, db, on(0), "01")
		for day := 1; day <= period; day++ {
			bluetoothScan(t, db, on(day))
		}
		require.Equal(t, "01", bluetoothCleanup(t, db, period))
	})
}
