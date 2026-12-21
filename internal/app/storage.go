package app

// storage.go watches the filesystem the database lives on, so a full disk is
// a warning in the log hours before writes start failing with "database or
// disk is full" (D-SEED-160).

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/shirou/gopsutil/v4/disk"
)

// A data disk is low when less than lowDiskFraction of it, or less than
// lowDiskBytes, is free, whichever is larger: the fraction for large disks,
// the floor for small appliance and container ones.
const (
	lowDiskFraction = 0.10
	lowDiskBytes    = 1 << 30
)

// DataDisk is the state of the filesystem that holds the database.
type DataDisk struct {
	Dir     string
	Free    uint64
	Total   uint64
	DBBytes int64 // the database file plus its WAL
	Low     bool
}

// CheckDataDisk reads the free space where the database lives.
func CheckDataDisk(persist *Persistence) (DataDisk, error) {
	path := persist.handle().Path()
	d := DataDisk{Dir: filepath.Dir(path)}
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
	d.Low = lowDisk(d.Free, d.Total)
	return d, nil
}

func lowDisk(free, total uint64) bool {
	return free < max(uint64(float64(total)*lowDiskFraction), lowDiskBytes)
}
