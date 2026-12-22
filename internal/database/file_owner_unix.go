//go:build !windows

package database

import (
	"os"
	"syscall"
)

// giveToOwnerOf makes file belong to whoever owns original, so a command run
// as root leaves a file the service account can open.
func giveToOwnerOf(file *os.File, original os.FileInfo) error {
	owner, ok := original.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	return file.Chown(int(owner.Uid), int(owner.Gid))
}
