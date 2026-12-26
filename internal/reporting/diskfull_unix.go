//go:build !windows

package reporting

import (
	"errors"
	"syscall"
)

// isDiskFull reports whether err says that the disk or the quota is full.
func isDiskFull(err error) bool {
	return errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT)
}
