//go:build !windows

package reporting_test

import (
	"io/fs"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/MustardSeedNetworks/seed/internal/reporting"
)

func TestAFullDiskIsAReason(t *testing.T) {
	t.Parallel()
	o := reporting.ExportFailedRun(&fs.PathError{Op: "write", Path: "/var/reports/r", Err: syscall.ENOSPC})
	assert.Equal(t, reporting.ReasonDiskFull, o.Reason)
	assert.Empty(t, o.Path)
}
