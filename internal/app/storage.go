package app

// storage.go watches the filesystem the database lives on, so a full disk is
// a warning in the log hours before writes start failing with "database or
// disk is full" (D-SEED-160).

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/shirou/gopsutil/v4/disk"

	"github.com/MustardSeedNetworks/seed/internal/database"
)

// A data disk is low when less than lowDiskFraction of it, or less than
// lowDiskBytes, is free, whichever is larger: the fraction for large disks,
// the floor for small appliance and container ones. It is also low when the
// database itself could not do its own work there; see database.SpaceNeeded.
const (
	lowDiskFraction = 0.10
	lowDiskBytes    = 1 << 30
)

// DataDisk is the state of the filesystem that holds the database.
type DataDisk struct {
	Dir     string `json:"-"`
	Free    uint64 `json:"free"`
	Total   uint64 `json:"total"`
	DBBytes int64  `json:"databaseBytes"` // the database file plus its WAL
	Low     bool   `json:"low"`
	// LogNeedsMB is what must be freed before the database's log can be written
	// back; until then it grows with every save. Absent when space is not short.
	LogNeedsMB uint64 `json:"logNeedsMb,omitempty"`
}

// CheckDataDisk reads the free space where the database lives.
func CheckDataDisk(ctx context.Context, persist *Persistence) (DataDisk, error) {
	path := persist.handle().Path()
	d := DataDisk{Dir: filepath.Dir(path), LogNeedsMB: persist.handle().LogNeedsMB()}
	usage, err := disk.Usage(d.Dir)
	if err != nil {
		return DataDisk{}, fmt.Errorf("data disk usage: %w", err)
	}
	d.Free, d.Total = usage.Free, usage.Total
	for _, f := range []string{path, path + "-wal"} {
		if info, statErr := os.Stat(f); statErr == nil {
			d.DBBytes += info.Size()
		}
	}
	// A copy of the database leaves its free pages out.
	unused, err := persist.handle().UnusedBytes(ctx)
	if err != nil {
		return DataDisk{}, err
	}
	d.Low = lowDisk(d.Free, d.Total, d.DBBytes-unused)
	return d, nil
}

// LimitDatabaseGrowth keeps the database from taking the last of its disk, so
// a purge still has room to run (#4315).
func LimitDatabaseGrowth(ctx context.Context, persist *Persistence) error {
	d, err := CheckDataDisk(ctx, persist)
	if err != nil {
		return err
	}
	return persist.handle().LimitGrowth(ctx, d.Free)
}

func lowDisk(free, total uint64, usedBytes int64) bool {
	return free < max(uint64(float64(total)*lowDiskFraction), lowDiskBytes, database.SpaceNeeded(usedBytes))
}
