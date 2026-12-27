//go:build !windows

package fsutil

import (
	"os"
	"syscall"
)

// GiveToOwnerOf makes file belong to whoever owns original, so a command run
// as root leaves a file the service account can open.
func GiveToOwnerOf(file *os.File, original os.FileInfo) error {
	owner, ok := original.Sys().(*syscall.Stat_t)
	if !ok {
		return nil
	}
	info, err := file.Stat()
	if err != nil {
		return err
	}
	// An account may not always give its own file the group of original.
	if now, known := info.Sys().(*syscall.Stat_t); known && now.Uid == owner.Uid {
		return nil
	}
	return file.Chown(int(owner.Uid), int(owner.Gid))
}
