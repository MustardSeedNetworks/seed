package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
)

// DeviceSweep is what one discovery sweep found out.
type DeviceSweep struct {
	At      time.Time
	Devices []SweptDevice
	// Covered are the networks that were swept whole, and whose silence counts.
	Covered []discovery.DeviceNetwork
	// NotAsked are addresses that the sweep did not ask in every way it can.
	NotAsked []string
}

// SweptDevice is a device that discovery knows. If it was heard in this sweep,
// Network says where; the zero value is for a network that cannot be told apart.
type SweptDevice struct {
	Device  Device
	Heard   bool
	Network discovery.DeviceNetwork
}

// RecordSweep stores the devices of a sweep, and counts its day (UTC) as missed for
// the devices that were last heard in one of the networks covered and were not heard
// now. A day counts once for a network, so a wrong clock costs one day for each wrong
// date and no more.
//
// A device that cannot be stored does not keep the others from it, but then the day
// does not count: it may have been heard. It counts at the next sweep.
func (r *DeviceRepository) RecordSweep(ctx context.Context, sweep DeviceSweep) error {
	var failed []error
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		heard := []string{}
		for i := range sweep.Devices {
			swept := &sweep.Devices[i]
			err := r.recordSwept(ctx, tx, swept)
			switch {
			case err == nil && swept.Heard:
				heard = append(heard, swept.Device.ID)
			case err != nil:
				err = fmt.Errorf("persisting device %s: %w", swept.Device.IPAddress, err)
				if !isConstraintError(err) {
					return err // SQLite may have ended the transaction
				}
				failed = append(failed, err)
			}
		}
		if len(failed) > 0 {
			return nil
		}
		return countMissedDeviceDay(ctx, tx, sweep, heard)
	})
	return errors.Join(append(failed, err)...)
}

func (r *DeviceRepository) recordSwept(ctx context.Context, tx *sql.Tx, swept *SweptDevice) error {
	if err := r.upsertByMAC(ctx, tx, &swept.Device); err != nil || !swept.Heard {
		return err
	}
	network, err := networkID(ctx, tx, swept.Network)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx,
		`UPDATE devices SET network_id = ?, missed_days = 0 WHERE id = ?`, network, swept.Device.ID)
	return err
}

// networkID is the stored ID of a network, NULL for one that is not known.
func networkID(ctx context.Context, tx *sql.Tx, network discovery.DeviceNetwork) (sql.NullInt64, error) {
	var id sql.NullInt64
	if network == (discovery.DeviceNetwork{}) {
		return id, nil
	}
	_, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO device_networks (prefix, gateway_mac) VALUES (?, ?)`,
		network.Prefix, network.GatewayMAC)
	if err != nil {
		return id, err
	}
	return id, tx.QueryRowContext(ctx, `SELECT id FROM device_networks WHERE prefix = ? AND gateway_mac = ?`,
		network.Prefix, network.GatewayMAC).Scan(&id)
}

func countMissedDeviceDay(ctx context.Context, tx *sql.Tx, sweep DeviceSweep, heard []string) error {
	heardJSON, err := json.Marshal(heard)
	if err != nil {
		return err
	}
	notAskedJSON, err := json.Marshal(append([]string{}, sweep.NotAsked...))
	if err != nil {
		return err
	}
	for _, network := range sweep.Covered {
		id, idErr := networkID(ctx, tx, network)
		if idErr != nil || !id.Valid {
			return idErr
		}
		res, addErr := tx.ExecContext(ctx, `INSERT OR IGNORE INTO device_scan_days (network_id, day) VALUES (?, ?)`,
			id, sweep.At.UTC().Format(time.DateOnly))
		if addErr != nil {
			return addErr
		}
		if added, addedErr := res.RowsAffected(); addedErr != nil {
			return addedErr
		} else if added == 0 {
			continue
		}
		if _, err = tx.ExecContext(ctx, `
			UPDATE devices SET missed_days = missed_days + 1
			WHERE network_id = ? AND id NOT IN (SELECT value FROM json_each(?))
			  AND ip_address NOT IN (SELECT value FROM json_each(?))
		`, id, string(heardJSON), string(notAskedJSON)); err != nil {
			return fmt.Errorf("count missed devices: %w", err)
		}
	}
	return nil
}

func isConstraintError(err error) bool {
	const primaryCode = 0xff
	var sqliteErr *sqlite.Error
	return errors.As(err, &sqliteErr) && sqliteErr.Code()&primaryCode == sqlite3.SQLITE_CONSTRAINT
}
