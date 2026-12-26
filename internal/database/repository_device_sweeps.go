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
	// LinkLocalGone are the MAC addresses of silent devices that are not at the IPv6
	// address either that a device keeps. A device that ARP did not hear last counts only
	// if it is one of them: it may have left the addresses that Seed knows, or have none.
	LinkLocalGone []string
	// AskedIPv6 are the stored IPv6 addresses that had their turn.
	AskedIPv6 []discovery.IPv6Address
	// NoSNMP is set if nobody could be asked by SNMP: the silence of a device that
	// answers nothing else says nothing.
	NoSNMP bool
}

// SweptDevice is a device that discovery knows. If it was heard in this sweep,
// Hearing says how.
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
		if err := noteAsked(ctx, tx, sweep); err != nil {
			return err
		}
		heard := []string{}
		for i := range sweep.Devices {
			swept := &sweep.Devices[i]
			err := r.recordSwept(ctx, tx, swept, sweep.At)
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

func (r *DeviceRepository) recordSwept(ctx context.Context, tx *sql.Tx, swept *SweptDevice, at time.Time) error {
	err := r.upsertByMAC(ctx, tx, &swept.Device, swept.Heard)
	if errors.Is(err, ErrDeviceNotFound) || errors.Is(err, ErrNetworkUnknown) {
		return nil // deleted while discovery still knows it, or for the next sweep to store
	}
	if err != nil || !swept.Heard {
		return err
	}
	if err = recordIPv6(ctx, tx, swept.Device.ID, swept.Hearing.IPv6, at); err != nil {
		return err
	}
	if swept.Hearing.IPv6Only {
		_, err = tx.ExecContext(
			ctx,
			`UPDATE devices SET missed_days = 0, snmp_only = 0, heard_over_ipv4 = 0 WHERE id = ?`,
			swept.Device.ID,
		)
		return err
	}
	network, err := networkID(ctx, tx, swept.Device.Place.Network)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx,
		`UPDATE devices SET network_id = ?, missed_days = 0, snmp_only = ?, heard_over_ipv4 = 1 WHERE id = ?`,
		network, swept.Hearing.SNMPOnly, swept.Device.ID)
	return err
}

const (
	// ipv6KeptPerDevice is enough for a month of a phone's daily addresses. An alert can
	// name an old one.
	ipv6KeptPerDevice = 32
	// ipv6OthersAskedPerDevice leaves room for other devices in a sweep. 11 sweeps ask all
	// addresses that are kept.
	ipv6OthersAskedPerDevice = 3
	// ipv6Order has the link-local ones first: a device keeps its own while the others
	// change.
	ipv6Order = `address LIKE 'fe80:%' DESC, last_heard DESC, address`
)

// recordIPv6 stores the IPv6 addresses at which a device was heard.
func recordIPv6(ctx context.Context, tx *sql.Tx, id string, addresses []string, at time.Time) error {
	if len(addresses) == 0 {
		return nil
	}
	list, err := json.Marshal(addresses)
	if err != nil {
		return err
	}
	for _, step := range []struct {
		query string
		args  []any
	}{
		// A clock that was ahead must not have an address keep its place until then.
		{
			`UPDATE device_ipv6_addresses SET last_heard = ?2 WHERE device_id = ?1 AND last_heard > ?2`,
			[]any{id, at.UTC().Format(time.RFC3339)},
		},
		{
			`INSERT INTO device_ipv6_addresses (device_id, address, last_heard, last_asked)
			SELECT ?1, value, ?2, ?2 FROM json_each(?3)
			WHERE true ON CONFLICT DO UPDATE SET last_heard = excluded.last_heard, last_asked = excluded.last_asked`,
			[]any{id, at.UTC().Format(time.RFC3339), string(list)},
		},
		// The same link-local address can be at another site as well.
		{`DELETE FROM device_ipv6_addresses WHERE device_id <> ? AND address NOT LIKE 'fe80:%'
			AND address IN (SELECT value FROM json_each(?))`, []any{id, string(list)}},
		{
			`DELETE FROM device_ipv6_addresses WHERE device_id = ?1 AND address NOT IN (
			SELECT address FROM device_ipv6_addresses WHERE device_id = ?1 ORDER BY ` + ipv6Order + ` LIMIT ?2)`,
			[]any{id, ipv6KeptPerDevice},
		},
	} {
		if _, err = tx.ExecContext(ctx, step.query, step.args...); err != nil {
			return fmt.Errorf("store the IPv6 addresses of a device: %w", err)
		}
	}
	return nil
}

// noteAsked stores which IPv6 addresses had their turn, so that the next sweep asks the
// others, also after a restart.
func noteAsked(ctx context.Context, tx *sql.Tx, sweep DeviceSweep) error {
	if len(sweep.AskedIPv6) == 0 {
		return nil
	}
	asked, err := json.Marshal(sweep.AskedIPv6)
	if err != nil {
		return err
	}
	// A clock that was ahead must not take an address's turn away until then.
	if _, err = tx.ExecContext(ctx, `
		UPDATE device_ipv6_addresses SET last_asked = ?1 WHERE last_asked > ?1 OR (device_id, address) IN (
			SELECT d.id, value ->> 'Address' FROM json_each(?2) JOIN devices d ON d.mac_address = value ->> 'MAC')`,
		sweep.At.UTC().Format(time.RFC3339), string(asked)); err != nil {
		return fmt.Errorf("note which IPv6 addresses were asked: %w", err)
	}
	return nil
}

// IPv6Addresses are the stored IPv6 addresses that a sweep asks: for each device all
// link-local ones, as it may have gone from one of them and be at another, and those of
// the others that were asked longest ago. If gatewayMAC tells the site, devices that were
// heard at another one are left out: they would take the turns of those here.
func (r *DeviceRepository) IPv6Addresses(ctx context.Context, gatewayMAC string) ([]discovery.IPv6Address, error) {
	rows, err := r.db.Query(ctx, `
		SELECT mac_address, address FROM (
			SELECT d.mac_address, a.address, a.address LIKE 'fe80:%' AS link_local, ROW_NUMBER() OVER (
				PARTITION BY a.device_id, a.address LIKE 'fe80:%' ORDER BY a.last_asked, a.address) AS turn
			FROM device_ipv6_addresses a JOIN devices d ON d.id = a.device_id
			LEFT JOIN device_networks n ON n.id = d.network_id
			WHERE COALESCE(d.mac_address, '') <> '' AND (?2 = '' OR COALESCE(n.gateway_mac, ?2) = ?2))
		WHERE link_local OR turn <= ?1
		ORDER BY mac_address, link_local DESC, turn`, ipv6OthersAskedPerDevice, gatewayMAC)
	if err != nil {
		return nil, fmt.Errorf("list the IPv6 addresses of the devices: %w", err)
	}
	defer rows.Close()
	var out []discovery.IPv6Address
	for rows.Next() {
		var a discovery.IPv6Address
		if err = rows.Scan(&a.MAC, &a.Address); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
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
	linkLocalGoneJSON, err := json.Marshal(append([]string{}, sweep.LinkLocalGone...))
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
		// A device whose places are all taken by link-local addresses may have lost the one
		// it is at: anybody on the link can claim addresses for it.
		if _, err = tx.ExecContext(ctx, `
			UPDATE devices SET missed_days = missed_days + 1, missed_on = ?1
			WHERE network_id = ?2 AND id NOT IN (SELECT value FROM json_each(?3))
			  AND COALESCE(ip_address, '') NOT IN (SELECT value FROM json_each(?4))
			  AND COALESCE(mac_address, '') NOT IN (SELECT value FROM json_each(?4))
			  AND NOT (snmp_only AND ?5)
			  AND (heard_over_ipv4 OR COALESCE(mac_address, '') IN (SELECT value FROM json_each(?7)))
			  AND (SELECT COUNT(*) FROM device_ipv6_addresses
			       WHERE device_id = devices.id AND address LIKE 'fe80:%') < ?8
			  AND date(last_seen) IS NOT ?1
			  AND (?6 OR COALESCE(missed_on, '') < ?1
			       AND ?1 = (SELECT MAX(day) FROM device_scan_days WHERE network_id = ?2))
		`, day, id, string(heardJSON), string(notAskedJSON), sweep.NoSNMP, added > 0,
			string(linkLocalGoneJSON), ipv6KeptPerDevice); err != nil {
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
