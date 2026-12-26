package database

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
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

// missedDevicesBatch caps the devices of one statement: their findings go with them, and
// scans wait for it to save.
const missedDevicesBatch = 1000

// deleteMissedDevices takes the days not heard, the row limit, what a finding's last
// change says once it has moved to the device's record with a MAC address, and the time
// before which the device was heard last, in seconds: one count alone deletes nothing,
// and nor does a time that cannot be read. Last comes what targetHosts returns, as
// JSON. A finding that has moved keeps nothing if a
// person has judged the same one there. Alerts name a device by its addresses or its
// polling target, in the source or in the subject of the anomaly behind them.
const deleteMissedDevices = `
	WITH alerted(name) AS (
		SELECT lower(device_id) FROM alerts WHERE device_id <> ''
		UNION SELECT lower(source) FROM alerts WHERE source <> ''
		-- Alerts on syslog messages and traps have the port, too: 192.0.2.9:162, [fe80::9]:162.
		UNION SELECT substr(source, 1, instr(source, ':') - 1) FROM alerts WHERE source LIKE '%.%:%'
		UNION SELECT lower(substr(source, 2, instr(source, ']') - 2)) FROM alerts WHERE source LIKE '[%]%'
		UNION SELECT lower(substr(source, 2, instr(source, '%') - 2)) FROM alerts WHERE source LIKE '[%' AND instr(source, '%') > 0
		UNION SELECT lower(substr(source, 1, instr(source, '%') - 1)) FROM alerts WHERE instr(source, '%') > 0
		-- Only CASE promises that damaged JSON is not read.
		UNION SELECT lower(subject) FROM (
			SELECT CASE WHEN json_valid(metadata_json) THEN metadata_json ->> 'subjectId' END AS subject FROM alerts)
			WHERE subject <> ''
		UNION SELECT lower(t.ip_address) FROM alerts a JOIN polling_targets t ON t.id = a.source)
	DELETE FROM devices WHERE id IN (
		SELECT d.id FROM devices d
		WHERE d.missed_days >= ?1 AND unixepoch(d.last_seen) < ?4 AND d.network_id IS NOT NULL
		  AND NOT EXISTS (SELECT 1 FROM device_authorizations a
			WHERE d.mac_address <> '' AND a.mac = d.mac_address COLLATE NOCASE)
		  AND lower(d.id) NOT IN alerted
		  AND lower(d.ip_address) NOT IN alerted
		  AND NOT EXISTS (SELECT 1 FROM device_ipv6_addresses a WHERE a.device_id = d.id AND lower(a.address) IN alerted)
		  AND lower(d.ip_address) NOT IN (SELECT value FROM json_each(?5))
		  AND rtrim(lower(COALESCE(d.hostname, '')), '.') NOT IN (SELECT value FROM json_each(?5))
		  AND NOT EXISTS (SELECT 1 FROM device_ipv6_addresses a
			WHERE a.device_id = d.id AND lower(a.address) IN (SELECT value FROM json_each(?5)))
		  AND lower(COALESCE(d.mac_address, '')) NOT IN alerted
		  AND NOT EXISTS (SELECT 1 FROM device_vulnerabilities v WHERE v.device_id = d.id AND (
			COALESCE(v.notes, '') <> ''
			OR EXISTS (SELECT 1 FROM vulnerability_status_history
				WHERE vulnerability_id = v.id AND actor IS NOT NULL)
			AND NOT EXISTS (
				SELECT 1 FROM vulnerability_status_history last
				JOIN devices other ON other.mac_address = substr(last.reason, length(?3) + 1) COLLATE NOCASE
				JOIN device_vulnerabilities there ON there.device_id = other.id AND there.cve_id = v.cve_id
				JOIN vulnerability_status_history judged
					ON judged.vulnerability_id = there.id AND judged.actor IS NOT NULL
				WHERE last.id = (SELECT MAX(id) FROM vulnerability_status_history WHERE vulnerability_id = v.id)
				  AND last.actor IS NULL AND substr(last.reason, 1, length(?3)) = ?3)))
		LIMIT ?2)`

// DeleteMissed removes the devices, with their findings, that Seed did not hear on at
// least days days on which it scanned their network, and records how many in the audit
// log. Kept are a device that an operator gave a class, one with a finding that a person
// has judged or noted something on, one that an alert names, and one whose address or
// name is that of a target for polling, for configuration backups or for the Windows inventory
// (see targetHosts).
// Seed does not count for a device whose network it does not know.
//
// A stop ends it between two batches. What was deleted is recorded even then; only a
// crash there loses the entry.
func (r *DeviceRepository) DeleteMissed(ctx context.Context, days int, now time.Time) (int64, error) {
	return r.deleteMissed(ctx, days, now, func() {})
}

// targetHosts are the hosts of all that an operator has Seed poll, back up or take the
// inventory of: addresses in their short spelling, names in lower case. A polling target
// that a scan added and nobody edited is not one of them once its network is known: it keeps
// the device's MAC address too, and so finds it again if it comes back.
func targetHosts(ctx context.Context, tx *sql.Tx) ([]string, error) {
	var storedJSON string
	if err := tx.QueryRowContext(ctx, `
		SELECT json_group_array(host) FROM (
			SELECT ip_address AS host FROM polling_targets WHERE NOT found OR edited OR network_prefix = ''
			UNION SELECT host FROM device_config_targets
			UNION SELECT host FROM wmi_targets)`).Scan(&storedJSON); err != nil {
		return nil, fmt.Errorf("read the hosts of the targets: %w", err)
	}
	var stored []string
	if err := json.Unmarshal([]byte(storedJSON), &stored); err != nil {
		return nil, fmt.Errorf("read the hosts of the targets: %w", err)
	}
	hosts := []string{}
	for _, host := range stored {
		if host = targetHost(host); host != "" {
			hosts = append(hosts, host)
		}
	}
	return hosts, nil
}

// targetHost cleans up the host of a target. The API takes that of a polling target as
// it was typed: with spaces, brackets, a port or zeros in front of a number. A dot at the
// end of a name only says that the name is complete.
func targetHost(typed string) string {
	host := strings.TrimSpace(typed)
	if withoutPort, _, err := net.SplitHostPort(host); err == nil {
		host = withoutPort
	}
	host = strings.TrimSuffix(strings.Trim(host, "[]"), ".")
	if addr, err := netip.ParseAddr(host); err == nil {
		return addr.Unmap().WithZone("").String()
	}
	numbers := strings.Split(host, ".")
	for i, number := range numbers {
		numbers[i] = cmp.Or(strings.TrimLeft(number, "0"), "0")
	}
	if addr, err := netip.ParseAddr(strings.Join(numbers, ".")); err == nil {
		return addr.String()
	}
	return strings.ToLower(host)
}

// deleteMissedBatch deletes at most limit devices.
func (r *DeviceRepository) deleteMissedBatch(
	ctx context.Context, days int, limit, heardBefore int64,
) (sql.Result, error) {
	var res sql.Result
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		targets, err := targetHosts(ctx, tx)
		if err != nil {
			return err
		}
		targetsJSON, err := json.Marshal(targets)
		if err != nil {
			return fmt.Errorf("encode the hosts of the targets: %w", err)
		}
		res, err = tx.ExecContext(ctx, deleteMissedDevices, days, limit, movedReason, heardBefore, string(targetsJSON))
		return err
	})
	return res, err
}

// deleteMissed calls afterBatch after each batch, when others can write.
func (r *DeviceRepository) deleteMissed(
	ctx context.Context, days int, now time.Time, afterBatch func(),
) (int64, error) {
	whole := context.WithoutCancel(ctx)
	heardBefore := now.AddDate(0, 0, -days).Unix()
	deleted, err := r.db.purge(ctx, "devices", missedDevicesBatch, func(limit int64) (sql.Result, error) {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		defer afterBatch()
		return r.deleteMissedBatch(whole, days, limit, heardBefore)
	})
	// The days that nobody asks for any more go with time. A clock that is ahead may take
	// today's as well, which then counts twice.
	_, daysErr := r.db.Exec(whole, `DELETE FROM device_scan_days WHERE day < ?`,
		now.UTC().AddDate(0, 0, -days).Format(time.DateOnly))
	err = errors.Join(err, daysErr)
	if deleted == 0 {
		return 0, err
	}
	// A network goes with its last device, and its days with it.
	_, networkErr := r.db.Exec(whole, `
		DELETE FROM device_networks WHERE id NOT IN (SELECT network_id FROM devices WHERE network_id IS NOT NULL)`)
	var noNetwork, noLinkLocal int
	countErr := r.db.QueryRow(whole, `
		SELECT COUNT(*) FILTER (WHERE network_id IS NULL), COUNT(*) FILTER (WHERE network_id IS NOT NULL
			AND NOT heard_over_ipv4 AND missed_days < ?2
			AND NOT EXISTS (SELECT 1 FROM device_ipv6_addresses WHERE device_id = d.id AND address LIKE 'fe80:%'))
		FROM devices d WHERE unixepoch(last_seen) < ?1`, heardBefore, days).Scan(&noNetwork, &noLinkLocal)
	return deleted, errors.Join(err, networkErr, countErr, r.db.RecordAuditLog(whole, &AuditLogEntry{
		Action:       "devices.expired",
		ResourceType: "devices",
		NewValueJSON: fmt.Sprintf(
			`{"deleted":%d,"scanDaysNotHeard":%d,"keptNetworkNotKnown":%d,"keptLinkLocalNotKnown":%d}`,
			deleted, days, noNetwork, noLinkLocal),
	}))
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

// DevicesNotChecked are the numbers of devices that were neither heard nor counted as
// missed since a date, by the reason.
type DevicesNotChecked struct {
	// NetworkNotKnown have no network whose scans could count.
	NetworkNotKnown int
	// NetworkNotScanned are in a network that no scan covered since.
	NetworkNotScanned int
	// LinkLocalNotKnown are in a network that was covered, but ARP did not hear them last,
	// and Seed does not know the IPv6 address that a device keeps.
	LinkLocalNotKnown int
	// NotAsked are the others in a network that was covered, by scans that did not ask them.
	NotAsked int
}

// CountNotChecked counts the devices that DeleteMissed cannot get to. since is the day
// from which on a device or a network counts as checked.
func (r *DeviceRepository) CountNotChecked(ctx context.Context, since time.Time) (DevicesNotChecked, error) {
	var n DevicesNotChecked
	err := r.db.QueryRow(ctx, `
		WITH scanned AS (SELECT DISTINCT network_id FROM device_scan_days WHERE day >= ?1)
		SELECT COALESCE(SUM(network_id IS NULL AND old), 0),
			COALESCE(SUM(network_id IS NOT NULL AND old AND network_id NOT IN scanned), 0),
			COALESCE(SUM(old AND network_id IN scanned AND not_known), 0),
			COALESCE(SUM(old AND network_id IN scanned AND NOT not_known), 0)
		FROM (SELECT network_id, max(date(last_seen), COALESCE(missed_on, '')) < ?1 AS old,
			NOT heard_over_ipv4 AND NOT EXISTS (SELECT 1 FROM device_ipv6_addresses
				WHERE device_id = d.id AND address LIKE 'fe80:%') AS not_known FROM devices d)
	`, since.UTC().Format(time.DateOnly)).Scan(
		&n.NetworkNotKnown, &n.NetworkNotScanned, &n.LinkLocalNotKnown, &n.NotAsked)
	if err != nil {
		return n, fmt.Errorf("count devices that are not checked: %w", err)
	}
	return n, nil
}

func isConstraintError(err error) bool {
	const primaryCode = 0xff
	var sqliteErr *sqlite.Error
	return errors.As(err, &sqliteErr) && sqliteErr.Code()&primaryCode == sqlite3.SQLITE_CONSTRAINT
}
