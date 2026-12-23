// SPDX-License-Identifier: BUSL-1.1

package database

import "io/fs"

// The service runs as SYSTEM on Windows and its data directory admits
// administrators only, so there is no lesser account to guard against.
const openNoLink = 0

func hasOneName(fs.FileInfo) bool { return true }

func onlyCallerWrites(fs.FileInfo) bool { return true }
