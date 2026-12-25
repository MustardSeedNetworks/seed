// SPDX-License-Identifier: BUSL-1.1

package paths

import (
	"path/filepath"
	"runtime"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"
)

// MayBeSameFile reports whether a and b are one file, whatever way they are written,
// or whether that cannot be told. A user who may not see the service's file has only
// its name to go by.
func MayBeSameFile(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	return errA == nil && errB == nil && sameName(absA, absB) || securedir.MayBeSameFile(a, b)
}

func sameName(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
