package app

// discovery_store.go supplies the database writers discovery and the
// vulnerability scanner persist through: devices keyed by MAC, each scan
// pass's findings under the device's persisted id, Bluetooth devices keyed by
// address, and the class an operator gives a device.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	discoveryanomaly "github.com/MustardSeedNetworks/seed/internal/discovery/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/discovery/enumerate"
	"github.com/MustardSeedNetworks/seed/internal/discovery/vuln"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// NewDeviceWriter returns discovery's database writer.
func NewDeviceWriter(persist *Persistence) discovery.DBDeviceWriter {
	return deviceWriter{db: persist.handle()}
}

// NewAuthorizationStore returns the store of the classes operators give
// discovered devices.
func NewAuthorizationStore(persist *Persistence) discoveryanomaly.AuthorizationStore {
	return persist.handle().DeviceAuthorizations()
}

// NewBluetoothStore returns the store every Bluetooth scan remembers its
// devices in.
func NewBluetoothStore(persist *Persistence) enumerate.BluetoothStore {
	return persist.handle().BluetoothDevices()
}

// NewVulnStore returns the vulnerability scanner's store. It persists the
// device first, so a finding never waits on the next discovery flush.
func NewVulnStore(persist *Persistence) vuln.Store {
	db := persist.handle()
	return vulnStore{devices: deviceWriter{db: db}, db: db}
}

type deviceWriter struct {
	db *database.DB
}

// PersistSweep upserts each device by MAC, so a device that comes back on a
// new address is updated in place. One failing device does not drop the rest
// of the flush; every failure is returned together.
func (w deviceWriter) PersistSweep(ctx context.Context, sweep discovery.DeviceSweep) error {
	rec := database.DeviceSweep{
		At: sweep.At, Covered: sweep.Covered, NotAsked: sweep.NotAsked, NoSNMP: sweep.NoSNMP,
		LinkLocalGone: sweep.LinkLocalGone, AskedIPv6: sweep.AskedIPv6,
	}
	for _, d := range sweep.Devices {
		hearing, heard := sweep.Heard[d]
		rec.Devices = append(
			rec.Devices,
			database.SweptDevice{Device: *deviceRecord(d), Heard: heard, Hearing: hearing},
		)
	}
	return w.db.Devices().RecordSweep(ctx, rec)
}

func (w deviceWriter) StoredAddresses(ctx context.Context) ([]string, error) {
	return w.db.Devices().Addresses(ctx)
}

func (w deviceWriter) StoredIPv6(ctx context.Context, gatewayMAC string) ([]discovery.IPv6Address, error) {
	return w.db.Devices().IPv6Addresses(ctx, gatewayMAC)
}

// deviceRecord is d as it is stored.
func deviceRecord(d *discovery.DiscoveredDevice) *database.Device {
	return &database.Device{
		ID:         d.MAC,
		IPAddress:  d.IP,
		MACAddress: d.MAC,
		Hostname:   d.Hostname,
		Vendor:     d.Vendor,
		DeviceType: d.OSGuess,
		LastSeen:   d.LastSeen,
		Place:      d.Place,
	}
}

// persist upserts one device and returns its stored id. A device without a MAC
// falls back to its address in its network.
func (w deviceWriter) persist(ctx context.Context, d *discovery.DiscoveredDevice) (string, error) {
	rec := deviceRecord(d)
	if err := w.db.Devices().UpsertByMAC(ctx, rec); err != nil {
		return "", err
	}
	return rec.ID, nil
}

type vulnStore struct {
	devices deviceWriter
	db      *database.DB
}

func (s vulnStore) SaveScan(
	ctx context.Context,
	device *discovery.DiscoveredDevice,
	result *discovery.DeviceVulnerabilities,
) error {
	deviceID, err := s.devices.persist(ctx, device)
	if errors.Is(err, database.ErrDeviceNotFound) {
		logging.FromContext(ctx).InfoContext(ctx,
			"The findings are not stored: it is not known yet in which network the device is", "ip", device.IP)
		return nil
	}
	if err != nil {
		return fmt.Errorf("persisting device %s: %w", device.IP, err)
	}

	findings := make([]database.VulnerabilityFinding, 0, len(result.Vulnerabilities))
	for i := range result.Vulnerabilities {
		v := &result.Vulnerabilities[i]
		findings = append(findings, database.VulnerabilityFinding{
			CVEID: v.CVEID,
			// Providers report NVD's upper-case severities; reports and the
			// scanner's own filter work in lower case.
			Severity:          strings.ToLower(v.Severity),
			CVSSScore:         v.Score,
			Description:       v.Description,
			AffectedComponent: result.Product,
			AffectedVersion:   result.Version,
		})
	}
	return s.db.Vulnerabilities().RecordScan(ctx, deviceID, findings, result.ScanTime)
}
