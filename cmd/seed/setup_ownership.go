package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

// Setup and reset write files the daemon has to read and replace. When root
// runs them on a host whose service has its own account, everything they
// create goes to the owner of the directory it is in, or the daemon cannot
// start.

const ownedDirMode fs.FileMode = 0o700

// ensureOwnedDir creates dir, and any missing directory above it, for an
// install the daemon has never run in (seed#4389). Each is private, and one
// that root creates gets the owner of the directory that was already there:
// the service account's own tree stays the account's, so the daemon can write
// the database. An existing dir is left alone.
//
// It does not go through securedir, whose rule that no directory above may be
// group-writable would refuse an archive unpacked under a 002 umask. The daemon
// creates the same directory under the same terms.
func ensureOwnedDir(dir string) error {
	existing := filepath.Clean(dir)
	for {
		_, err := os.Stat(existing)
		if err == nil {
			break
		}
		parent := filepath.Dir(existing)
		if !errors.Is(err, fs.ErrNotExist) || parent == existing {
			return err
		}
		existing = parent
	}
	missing, err := filepath.Rel(existing, dir)
	if err != nil || missing == "." {
		return err
	}
	root, err := os.OpenRoot(existing)
	if err != nil {
		return err
	}
	defer root.Close()
	return makeOwnedDirs(root, missing)
}

// saveOwnedConfig saves cfg for the daemon that will run from configPath.
func saveOwnedConfig(cfg *config.Config, configPath string) error {
	if err := ensureOwnedDir(filepath.Dir(configPath)); err != nil {
		return fmt.Errorf("creating the config directory: %w", err)
	}
	if err := cfg.Save(configPath); err != nil {
		return err
	}
	return giveDirOwner(configPath)
}

// makeOwnedDirs creates path below root one directory at a time. Working
// through the opened root keeps a link swapped in along the way from leading
// root's chown out of the tree.
func makeOwnedDirs(root *os.Root, path string) error {
	if parent := filepath.Dir(path); parent != "." {
		if err := makeOwnedDirs(root, parent); err != nil {
			return err
		}
	}
	if err := root.Mkdir(path, ownedDirMode); err != nil {
		return err
	}
	return giveOwnerOf(root, path)
}
