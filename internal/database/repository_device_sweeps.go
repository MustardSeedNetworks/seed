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
	// NotAsked are IP and MAC addresses that the sweep did not ask in every way it can.
	NotAsked []string
	// NoSNMP is set if nobody could be asked by SNMP: the silence of a device that
	// answers nothing else says nothing.
	NoSNMP bool
}

// SweptDevice is a device that discovery knows. If it was heard in this sweep,
// Hearing says where and how.
type SweptDevice struct {
	Device  Device
	Heard   bool
	Hearing discovery.Hearing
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
	if swept.Hearing.IPv6Only {
		_, err := tx.ExecContext(ctx, `UPDATE devices SET missed_days = 0, snmp_only = 0 WHERE id = ?`, swept.Device.ID)
		return err
	}
	network, err := networkID(ctx, tx, swept.Hearing.Network)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx,
		`UPDATE devices SET network_id = ?, missed_days = 0, snmp_only = ? WHERE id = ?`,
		network, swept.Hearing.SNMPOnly, swept.Device.ID)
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
	day := sweep.At.UTC().Format(time.DateOnly)
	for _, network := range sweep.Covered {
		id, idErr := networkID(ctx, tx, network)
		if idErr != nil || !id.Valid {
			return idErr
		}
		res, addErr := tx.ExecContext(ctx, `INSERT OR IGNORE INTO device_scan_days (network_id, day) VALUES (?, ?)`,
			id, day)
		if addErr != nil {
			return addErr
		}
		added, addedErr := res.RowsAffected()
		if addedErr != nil {
			return addedErr
		}
		// A scan that did not cover the network may have heard the device earlier that day.
		// A later sweep of the day counts it for those that an earlier one did not ask, if
		// it is the network's last day so far: the clock may have been wrong.
		if _, err = tx.ExecContext(ctx, `
			UPDATE devices SET missed_days = missed_days + 1, missed_on = ?1
			WHERE network_id = ?2 AND id NOT IN (SELECT value FROM json_each(?3))
			  AND COALESCE(ip_address, '') NOT IN (SELECT value FROM json_each(?4))
			  AND COALESCE(mac_address, '') NOT IN (SELECT value FROM json_each(?4))
			  AND NOT (snmp_only AND ?5)
			  AND date(last_seen) IS NOT ?1
			  AND (?6 OR COALESCE(missed_on, '') < ?1
			       AND ?1 = (SELECT MAX(day) FROM device_scan_days WHERE network_id = ?2))
		`, day, id, string(heardJSON), string(notAskedJSON), sweep.NoSNMP, added > 0); err != nil {
			return fmt.Errorf("count missed devices: %w", err)
		}
	}
	return nil
}

// Addresses are the IP addresses of the devices.
func (r *DeviceRepository) Addresses(ctx context.Context) ([]string, error) {
	var addresses string
	err := r.db.QueryRow(ctx,
		`SELECT json_group_array(DISTINCT ip_address) FROM devices WHERE ip_address IS NOT NULL`).Scan(&addresses)
	if err != nil {
		return nil, fmt.Errorf("list the addresses of the devices: %w", err)
	}
	var out []string
	return out, json.Unmarshal([]byte(addresses), &out)
}

func isConstraintError(err error) bool {
	const primaryCode = 0xff
	var sqliteErr *sqlite.Error
	return errors.As(err, &sqliteErr) && sqliteErr.Code()&primaryCode == sqlite3.SQLITE_CONSTRAINT
}
