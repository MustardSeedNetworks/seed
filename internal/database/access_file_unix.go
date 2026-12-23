// SPDX-License-Identifier: BUSL-1.1

//go:build unix

package database

import (
	"io/fs"
	"os"
	"syscall"
)

const openNoLink = syscall.O_NOFOLLOW | syscall.O_NONBLOCK

func hasOneName(info fs.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Nlink == 1
}

func onlyCallerWrites(dir fs.FileInfo) bool {
	st, ok := dir.Sys().(*syscall.Stat_t)
	const others = 0o022
	return ok && int(st.Uid) == os.Geteuid() && dir.Mode().Perm()&others == 0
}
