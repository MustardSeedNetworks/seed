// SPDX-License-Identifier: BUSL-1.1

//go:build unix

package main

import (
	"testing"

	"golang.org/x/sys/unix"
)

// ownAttribute gives dataDir an attribute of its own. The updater then cannot
// replace the whole directory in one step and moves its entries one by one.
func ownAttribute(t *testing.T, dataDir string) {
	t.Helper()
	if err := unix.Setxattr(dataDir, "user.seed-test", []byte("1"), 0); err != nil {
		t.Skipf("this file system has no extended attributes: %v", err)
	}
}
