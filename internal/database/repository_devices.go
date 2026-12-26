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
// case. One without a MAC address goes by its IP address, and only to a record
// that never had one: at another site, or missing from the ARP table, it would
// take over the record of a device that has.
func (r *DeviceRepository) UpsertByMAC(ctx context.Context, device *Device) error {
	return r.db.WithTx(ctx, func(tx *sql.Tx) error { return r.upsertByMAC(ctx, tx, device) })
}

// ErrDeviceDeleted is for a device that is stored no longer and was not heard lately.
var ErrDeviceDeleted = errors.New("the device has been deleted")

// UpsertHeardSince is UpsertByMAC for a copy of a device that may be old: it does not
// bring back one that is stored no longer, unless it was heard since cutoff.
func (r *DeviceRepository) UpsertHeardSince(ctx context.Context, device *Device, cutoff time.Time) error {
	return r.db.WithTx(ctx, func(tx *sql.Tx) error {
		if !device.LastSeen.IsZero() && device.LastSeen.Before(cutoff) {
			query, key := storedDeviceQuery(device.MACAddress, device.IPAddress)
			if _, err := r.scanDevice(tx.QueryRowContext(ctx, query, key)); errors.Is(err, ErrDeviceNotFound) {
				return ErrDeviceDeleted
			} else if err != nil {
				return fmt.Errorf("failed to check existing device: %w", err)
			}
		}
		return r.upsertByMAC(ctx, tx, device)
	})
}

// storedDeviceQuery finds the record of a device: by its MAC address if it has one.
func storedDeviceQuery(mac, ip string) (string, string) {
	if mac == "" {
		return deviceWithoutMAC, ip
	}
	return deviceForMAC, strings.ToUpper(mac)
}

func (r *DeviceRepository) upsertByMAC(ctx context.Context, tx *sql.Tx, device *Device) error {
	mac := strings.ToUpper(device.MACAddress)
	if device.ID == device.MACAddress {
		device.ID = mac
	}
	device.MACAddress = mac
	query, key := storedDeviceQuery(mac, device.IPAddress)
	existing, err := r.scanDevice(tx.QueryRowContext(ctx, query, key))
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

	// deviceWithoutMAC leaves out the records that lost their MAC address.
	deviceWithoutMAC = `
		SELECT id, ip_address, mac_address, hostname, vendor, device_type, os_family,
		       first_seen, last_seen, ports_json, metadata_json
		FROM devices
		WHERE ip_address = ? AND COALESCE(mac_address, '') = '' AND id NOT LIKE '__:__:__:__:__:__'
		ORDER BY last_seen DESC, id LIMIT 1`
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
