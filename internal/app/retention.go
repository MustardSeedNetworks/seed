package app

// retention.go applies the operator's data-retention window (#755) to the
// database, so the api's maintenance loop never builds a persistence policy
// itself (ADR-0020).

import (
	"context"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/database"
)

// Alerts, audit logs and devices outlive the operator's retention
// window by these factors.
const (
	retentionAlertsMultiplier   = 2
	retentionAuditLogMultiplier = 3
	// More than a year by default, for a device that comes once a year.
	retentionDeviceMultiplier = 5
	// retentionDeviceMinimum leaves time to notice a device that Seed cannot hear although
	// it is there, such as a Windows computer that uses only IPv6.
	retentionDeviceMinimum = 90
)

// deviceMissedDays is after how many days with a scan of its network a silent device goes.
// Retention that is off keeps them all.
func deviceMissedDays(retentionDays int) int {
	if retentionDays <= 0 {
		return 0
	}
	return max(retentionDeviceMinimum, retentionDays*retentionDeviceMultiplier)
}

// RunDataRetention applies one pass of the retention policy derived from
// retentionDays, which must be positive: a zero window means retention is off,
// never "delete all". rollupDailyDays is the anomaly daily-rollup horizon for
// the current tier; the caller resolves it per pass so an in-place license
// upgrade takes effect on the next one (ADR-0028 §4).
func RunDataRetention(
	ctx context.Context, persist *Persistence, retentionDays, rollupDailyDays int,
) (*database.CleanupResult, error) {
	return persist.handle().RunCleanup(ctx, database.RetentionPolicy{
		MetricsDays:         retentionDays,
		AlertsDays:          retentionDays * retentionAlertsMultiplier,
		SpeedTestDays:       retentionDays,
		AuditLogDays:        retentionDays * retentionAuditLogMultiplier,
		BluetoothMissedDays: retentionDays * retentionDeviceMultiplier,
		DeviceMissedDays:    deviceMissedDays(retentionDays),
		// Resolved anomalies age out on their own fixed 90d window (ADR-0021);
		// active anomalies are never purged, so this is independent of the
		// operator's general retention window.
		AnomalyResolvedDays:    database.DefaultRetentionPolicy().AnomalyResolvedDays,
		AnomalyRollupDailyDays: rollupDailyDays,
		MicroburstDays:         retentionDays,
		VoIPDays:               retentionDays,
		// Raw SNMP observations keep their own fixed 2-day window
		// (D-SEED-160): they are snapshots nothing reads as history.
		SNMPObservationDays: database.DefaultRetentionPolicy().SNMPObservationDays,
		ListenerEventDays:   retentionDays,
	})
}

// DeviceRetention says after how many days with a scan of its network Seed deletes a
// device that it did not hear, 0 for never, and how many devices nothing counts for.
type DeviceRetention struct {
	database.DevicesNotChecked

	ScanDays int
}

// ReadDeviceRetention reads the numbers for the operator's window of retentionDays.
func ReadDeviceRetention(
	ctx context.Context, persist *Persistence, retentionDays int, now time.Time,
) (DeviceRetention, error) {
	if retentionDays <= 0 {
		return DeviceRetention{}, nil
	}
	days := deviceMissedDays(retentionDays)
	notChecked, err := persist.handle().Devices().CountNotChecked(ctx, now.AddDate(0, 0, -days))
	return DeviceRetention{ScanDays: days, DevicesNotChecked: notChecked}, err
}
