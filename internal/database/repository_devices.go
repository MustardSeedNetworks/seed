package database

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
)

// ErrDeviceNotFound is returned when a device is not found.
var ErrDeviceNotFound = errors.New("device not found")

// ErrNetworkUnknown is returned for a device that may be one that is stored already, or
// another with the same address.
var ErrNetworkUnknown = errors.New(
	"not stored, as the last scan did not hear the gateway and so cannot tell the network: try again after the next",
)

// DeviceRepository provides operations for discovered devices. They belong to
// the install, not to a client: the table has no client_id.
type DeviceRepository struct {
	db *DB
}

// Create creates a new device record. LastSeen is when the device was heard, now
// if it is not set.
func (r *DeviceRepository) Create(ctx context.Context, device *Device) error {
	return r.db.WithTx(ctx, func(tx *sql.Tx) error { return createDevice(ctx, tx, device) })
}

func createDevice(ctx context.Context, tx *sql.Tx, device *Device) error {
	if device.ID == "" {
		device.ID = uuid.New().String()
	}
	if device.LastSeen.IsZero() {
		device.LastSeen = time.Now()
	}
	if device.FirstSeen.IsZero() {
		device.FirstSeen = device.LastSeen
	}

	_, err := tx.ExecContext(ctx, `
		INSERT INTO devices
		(id, ip_address, mac_address, hostname, vendor, device_type, os_family,
		 first_seen, last_seen, ports_json, metadata_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, device.ID, device.IPAddress, device.MACAddress, device.Hostname,
		device.Vendor, device.DeviceType, device.OSFamily,
		device.FirstSeen.UTC().Format(time.RFC3339), device.LastSeen.UTC().Format(time.RFC3339),
		device.PortsJSON, device.Metadata)
	if err != nil {
		return fmt.Errorf("failed to create device: %w", err)
	}

	return nil
}

// GetByIP retrieves a device by IP address.
func (r *DeviceRepository) GetByIP(ctx context.Context, ip string) (*Device, error) {
	row := r.db.QueryRow(ctx, `
		SELECT id, ip_address, mac_address, hostname, vendor, device_type, os_family,
		       first_seen, last_seen, ports_json, metadata_json
		FROM devices WHERE ip_address = ?
	`, ip)

	return r.scanDevice(row)
}

// UpsertByMAC creates or updates a device based on MAC address, stored in upper
// case. One without a MAC address goes by its IP address in its network, and only to
// a record that never had one: at another site, or missing from the ARP table, it
// would take over the record of a device that has.
func (r *DeviceRepository) UpsertByMAC(ctx context.Context, device *Device) error {
	return r.db.WithTx(ctx, func(tx *sql.Tx) error { return r.upsertByMAC(ctx, tx, device, true) })
}

// ErrDeviceDeleted is for a device that is stored no longer and was not heard lately.
var ErrDeviceDeleted = errors.New("the device has been deleted")

// UpsertHeardSince is UpsertByMAC for a copy of a device that may be old: it does not
// bring back one that is stored no longer, unless it was heard since cutoff.
func (r *DeviceRepository) UpsertHeardSince(ctx context.Context, device *Device, cutoff time.Time) error {
	return r.db.WithTx(ctx, func(tx *sql.Tx) error {
		if !device.LastSeen.IsZero() && device.LastSeen.Before(cutoff) {
			if err := r.checkStored(ctx, tx, device); err != nil {
				return err
			}
		}
		return r.upsertByMAC(ctx, tx, device, true)
	})
}

// checkStored returns ErrDeviceDeleted if the device has no record, or ErrNetworkUnknown
// if one in another network may be its own.
func (r *DeviceRepository) checkStored(ctx context.Context, tx *sql.Tx, device *Device) error {
	if device.MACAddress != "" {
		_, err := r.scanDevice(tx.QueryRowContext(ctx, deviceForMAC, strings.ToUpper(device.MACAddress)))
		if errors.Is(err, ErrDeviceNotFound) {
			return ErrDeviceDeleted
		}
		return err
	}
	network, err := networkID(ctx, tx, device.Place.Network)
	if err != nil {
		return err
	}
	if _, err = r.deviceByAddress(ctx, tx, device, network, true); !errors.Is(err, ErrDeviceNotFound) {
		return err
	}
	if err = checkNetworkMissed(ctx, tx, device); err != nil {
		return err
	}
	return ErrDeviceDeleted
}

// upsertByMAC is UpsertByMAC. A device that is not present and has no MAC address gets no
// new record: ErrDeviceNotFound.
func (r *DeviceRepository) upsertByMAC(ctx context.Context, tx *sql.Tx, device *Device, present bool) error {
	mac := strings.ToUpper(device.MACAddress)
	if device.ID == device.MACAddress {
		device.ID = mac
	}
	device.MACAddress = mac
	if mac == "" {
		return r.upsertByAddress(ctx, tx, device, present)
	}
	existing, err := r.scanDevice(tx.QueryRowContext(ctx, deviceForMAC, mac))
	if errors.Is(err, ErrDeviceNotFound) {
		// Before 0.240.0 the record of an IP address went on to the next device
		// there, under the ID of the first.
		var taken bool
		row := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM devices WHERE id = ?)", device.ID)
		if err = row.Scan(&taken); err != nil {
			return fmt.Errorf("failed to check the device's ID: %w", err)
		}
		if taken {
			device.ID = ""
		}
		return createDevice(ctx, tx, device)
	}
	if err != nil {
		return fmt.Errorf("failed to check existing device: %w", err)
	}
	return replaceDevice(ctx, tx, device, existing)
}

// upsertByAddress stores a device without a MAC address. Where its network is known, its
// record is the one of the address there; a record of an unknown network may be another
// site's, unless it is from the time that this computer has been here. If the sweep only
// missed the gateway, a device whose address has a record in some network gets no second
// one, but ErrNetworkUnknown: the next sweep tells whether it is that one. A device that is
// not present updates the record of its own network only.
func (r *DeviceRepository) upsertByAddress(ctx context.Context, tx *sql.Tx, device *Device, present bool) error {
	network, err := networkID(ctx, tx, device.Place.Network)
	if err != nil {
		return err
	}
	existing, err := r.deviceByAddress(ctx, tx, device, network, present)
	switch {
	case errors.Is(err, ErrDeviceNotFound) && present:
		err = createByAddress(ctx, tx, device)
	case err == nil:
		err = replaceDevice(ctx, tx, device, existing)
	}
	if err != nil || !network.Valid {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE devices SET network_id = ? WHERE id = ?`, network, device.ID)
	return err
}

// deviceByAddress finds the record of a device without a MAC address.
func (r *DeviceRepository) deviceByAddress(
	ctx context.Context, tx *sql.Tx, device *Device, network sql.NullInt64, present bool,
) (*Device, error) {
	return r.scanDevice(tx.QueryRowContext(ctx, deviceWithoutMAC, device.IPAddress, network,
		device.Place.Since.UTC().Format(time.RFC3339), time.Now().UTC().Format(time.RFC3339), present))
}

func createByAddress(ctx context.Context, tx *sql.Tx, device *Device) error {
	if err := checkNetworkMissed(ctx, tx, device); err != nil {
		return err
	}
	return createDevice(ctx, tx, device)
}

// checkNetworkMissed returns ErrNetworkUnknown if the sweep only missed the gateway and the
// device's address has a record in some network.
func checkNetworkMissed(ctx context.Context, tx *sql.Tx, device *Device) error {
	if !device.Place.Missed {
		return nil
	}
	var known bool
	row := tx.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM devices
		WHERE ip_address = ? AND COALESCE(mac_address, '') = '' AND id NOT LIKE '__:__:__:__:__:__'
		  AND network_id IS NOT NULL
	)`, device.IPAddress)
	if err := row.Scan(&known); err != nil {
		return fmt.Errorf("failed to look for the device in other networks: %w", err)
	}
	if known {
		return ErrNetworkUnknown
	}
	return nil
}

func replaceDevice(ctx context.Context, tx *sql.Tx, device, existing *Device) error {
	device.ID = existing.ID
	device.FirstSeen = existing.FirstSeen
	device.LastSeen = discovery.LastHeard(existing.LastSeen, device.LastSeen, time.Now())
	device.IPAddress = cmp.Or(device.IPAddress, existing.IPAddress) // heard over IPv6 only
	return updateDevice(ctx, tx, device)
}

func updateDevice(ctx context.Context, tx *sql.Tx, device *Device) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE devices
		SET ip_address = ?, mac_address = ?, hostname = ?, vendor = ?,
		    device_type = ?, os_family = ?, last_seen = ?,
		    ports_json = ?, metadata_json = ?
		WHERE id = ?
	`, device.IPAddress, device.MACAddress, device.Hostname, device.Vendor,
		device.DeviceType, device.OSFamily, device.LastSeen.UTC().Format(time.RFC3339),
		device.PortsJSON, device.Metadata, device.ID)
	if err != nil {
		return fmt.Errorf("failed to update device: %w", err)
	}
	return nil
}

const (
	// deviceForMAC finds the record of a MAC address given in upper case. Until
	// 0.308.0 Windows stored them in lower case, and a device could lose its own;
	// it is then still the record's ID. Of several, the one heard last counts.
	deviceForMAC = `
		SELECT id, ip_address, mac_address, hostname, vendor, device_type, os_family,
		       first_seen, last_seen, ports_json, metadata_json
		FROM devices
		WHERE mac_address IN (?1, lower(?1))
		   OR (id IN (?1, lower(?1)) AND COALESCE(mac_address, '') = '')
		ORDER BY COALESCE(mac_address, '') = '', last_seen DESC, id LIMIT 1`

	// deviceWithoutMAC leaves out the records that lost their MAC address. Those of the
	// second in which this computer came here may be older, and those of the future are
	// from before the clock lost its time.
	deviceWithoutMAC = `
		SELECT id, ip_address, mac_address, hostname, vendor, device_type, os_family,
		       first_seen, last_seen, ports_json, metadata_json
		FROM devices
		WHERE ip_address = ?1 AND COALESCE(mac_address, '') = '' AND id NOT LIKE '__:__:__:__:__:__'
		  AND (network_id = ?2 OR ?5 AND network_id IS NULL
			AND (?2 IS NULL OR first_seen > ?3 AND first_seen <= ?4))
		ORDER BY network_id IS NULL, last_seen DESC, id LIMIT 1`
)

// scanDevice scans a device from a row.
func (r *DeviceRepository) scanDevice(row *sql.Row) (*Device, error) {
	var d Device
	var firstSeen, lastSeen string
	var mac, hostname, vendor, deviceType, osFamily, ports, metadata sql.NullString

	err := row.Scan(&d.ID, &d.IPAddress, &mac, &hostname, &vendor, &deviceType, &osFamily,
		&firstSeen, &lastSeen, &ports, &metadata)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrDeviceNotFound
		}
		return nil, fmt.Errorf("failed to scan device: %w", err)
	}

	d.MACAddress = mac.String
	d.Hostname = hostname.String
	d.Vendor = vendor.String
	d.DeviceType = deviceType.String
	d.OSFamily = osFamily.String
	d.PortsJSON = ports.String
	d.Metadata = metadata.String
	if t, parseErr := time.Parse(time.RFC3339, firstSeen); parseErr == nil {
		d.FirstSeen = t
	}
	if t, parseErr := time.Parse(time.RFC3339, lastSeen); parseErr == nil {
		d.LastSeen = t
	}
	return &d, nil
}
