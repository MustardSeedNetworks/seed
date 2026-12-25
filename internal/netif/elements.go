// SPDX-License-Identifier: BUSL-1.1

//go:build linux || windows

package netif

import "slices"

// sameElements compares two lists whose order does not matter.
func sameElements[T comparable](a, b []T) bool {
	return len(a) == len(b) && !slices.ContainsFunc(a, func(e T) bool { return !slices.Contains(b, e) })
}
