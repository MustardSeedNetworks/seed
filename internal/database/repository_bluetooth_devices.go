package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
)

// bluetoothTimeFormat keeps millisecond precision at a fixed width so the
// seen times sort correctly as text, the same reason as flowTimeFormat.
const bluetoothTimeFormat = "2006-01-02T15:04:05.000Z"

// BluetoothDevicesRepository owns bluetooth_devices, written by every
// Bluetooth scan (P-E3).
type BluetoothDevicesRepository struct {
	db *DB
}

// RememberBluetoothDevices upserts every device by address in one
// transaction and sets each one's ID and FirstSeen to the stored values, so a
// device heard before keeps the identity and first-seen time of its first
// scan. A name or vendor this scan did not hear keeps the stored one.
//
// The other devices were missed on the day of at, once a day. A scan that heard
// nothing counts for none: the radio may be at fault. A day counts once ever, so
// a clock that is wrong costs one day for each wrong date and no more.
func (r *BluetoothDevicesRepository) RememberBluetoothDevices(
	ctx context.Context, devices []discovery.BluetoothDevice, at time.Time,
) error {
	if len(devices) == 0 {
		return nil
	}
	day := at.UTC().Format(time.DateOnly)
	return r.db.WithTx(ctx, func(tx *sql.Tx) error {
		if err := countMissedDay(ctx, tx, day); err != nil {
			return fmt.Errorf("count missed bluetooth devices: %w", err)
		}
		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO bluetooth_devices
			  (address, id, address_type, name, vendor, type, device_class, appearance,
			   class_of_device, manufacturer_id, rssi, tx_power, first_seen, last_seen)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (address) DO UPDATE SET
			  address_type    = excluded.address_type,
			  name            = COALESCE(NULLIF(excluded.name, ''), name),
			  vendor          = COALESCE(NULLIF(excluded.vendor, ''), vendor),
			  type            = excluded.type,
			  device_class    = excluded.device_class,
			  appearance      = excluded.appearance,
			  class_of_device = excluded.class_of_device,
			  manufacturer_id = excluded.manufacturer_id,
			  rssi            = excluded.rssi,
			  tx_power        = excluded.tx_power,
			  last_seen       = excluded.last_seen
			RETURNING id, first_seen
		`)
		if err != nil {
			return fmt.Errorf("prepare bluetooth_devices upsert: %w", err)
		}
		defer func() { _ = stmt.Close() }()
		for i := range devices {
			d := &devices[i]
			var firstSeen string
			if scanErr := stmt.QueryRowContext(ctx,
				d.Address, d.ID, string(d.AddressType), d.Name, d.Vendor, string(d.Type),
				string(d.DeviceClass), d.Appearance, d.ClassOfDev, d.ManufacturerID,
				d.RSSI, d.TxPower,
				d.FirstSeen.UTC().Format(bluetoothTimeFormat), d.LastSeen.UTC().Format(bluetoothTimeFormat),
			).Scan(&d.ID, &firstSeen); scanErr != nil {
				return fmt.Errorf("upsert bluetooth device %s: %w", d.Address, scanErr)
			}
			seen, parseErr := time.Parse(bluetoothTimeFormat, firstSeen)
			if parseErr != nil {
				return fmt.Errorf("bluetooth device %s first_seen %q: %w", d.Address, firstSeen, parseErr)
			}
			d.FirstSeen = seen
		}
		return nil
	})
}

// countMissedDay counts day for every device, unless an earlier scan has done so.
// The devices heard go back to 0 when their last_seen is written, by a trigger.
func countMissedDay(ctx context.Context, tx *sql.Tx, day string) error {
	res, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO bluetooth_scan_days (day) VALUES (?)`, day)
	if err != nil {
		return err
	}
	if added, addedErr := res.RowsAffected(); addedErr != nil || added == 0 {
		return addedErr
	}
	_, err = tx.ExecContext(ctx, `UPDATE bluetooth_devices SET missed_days = missed_days + 1`)
	return err
}

// DeleteMissed removes the devices that Seed did not hear on at least days
// days with a scan, and records how many in the audit log.
func (r *BluetoothDevicesRepository) DeleteMissed(ctx context.Context, days int) (int64, error) {
	deleted, err := r.db.purgeOlderThan(ctx, "bluetooth_devices", `
		DELETE FROM bluetooth_devices WHERE address IN
			(SELECT address FROM bluetooth_devices WHERE missed_days >= ? LIMIT ?)`, days)
	if deleted == 0 {
		return 0, err
	}
	// A stop ends ctx, also between the deletion and its entry. A crash there
	// loses the entry.
	return deleted, errors.Join(err, r.db.RecordAuditLog(context.WithoutCancel(ctx), &AuditLogEntry{
		Action: "bluetooth.devices.expired", ResourceType: "bluetooth_devices",
		NewValueJSON: fmt.Sprintf(`{"deleted":%d,"scanDaysNotHeard":%d}`, deleted, days),
	}))
}
