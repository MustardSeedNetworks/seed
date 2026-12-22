//go:build !windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// giveOwnerOf gives the directory at path the owner and group of root. Only
// root can create a directory in a tree that is not its own.
func giveOwnerOf(root *os.Root, path string) error {
	if os.Geteuid() != 0 {
		return nil
	}
	owner, err := ownerOf(root.Stat("."))
	if err != nil {
		return err
	}
	return root.Lchown(path, int(owner.Uid), int(owner.Gid))
}

// giveDirOwner gives a file root has just written the owner of its directory.
// It touches only a plain file of root's own with no second name: the account
// that owns the directory could have put anything else there. That leaves a
// config linked in from elsewhere as root saved it.
func giveDirOwner(path string) error {
	if os.Geteuid() != 0 {
		return nil
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer root.Close()
	owner, err := ownerOf(root.Stat("."))
	if err != nil {
		return err
	}
	name := filepath.Base(path)
	if info, statErr := root.Lstat(name); statErr != nil || !info.Mode().IsRegular() {
		return statErr
	}
	// Judged and changed through one handle, so nothing can be swapped between.
	file, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	st, err := ownerOf(file.Stat())
	if err != nil {
		return err
	}
	if st.Uid != 0 || st.Nlink != 1 || st.Mode&syscall.S_IFMT != syscall.S_IFREG {
		return nil
	}
	if err = file.Chown(int(owner.Uid), int(owner.Gid)); err != nil {
		return fmt.Errorf("give %s to the owner of its directory: %w", path, err)
	}
	return nil
}

func ownerOf(info os.FileInfo, err error) (*syscall.Stat_t, error) {
	if err != nil {
		return nil, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return nil, errors.New("the file system does not report owners")
	}
	return st, nil
}
