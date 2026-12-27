// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/MustardSeedNetworks/roots/pkg/runas"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
)

// privateDirMode is for a directory of the install that a command creates. It
// does not go through securedir, whose rule that no directory above may be
// group-writable would refuse an archive unpacked under a 002 umask. The daemon
// creates the same directory under the same terms.
const privateDirMode fs.FileMode = 0o700

// actAsOwner makes a command that root runs continue as the account the install
// belongs to, for good. The paths come from a config that account can write, so
// everything after this runs with its rights. The administrator's own files
// have to be open by now.
func (l layout) actAsOwner() error {
	dirs := []string{l.lockDir(), filepath.Dir(l.DBPath)}
	err := runas.OwnerOf(dirs...)
	if !errors.Is(err, runas.ErrOwnersDiffer) {
		return err
	}
	// One that is not there yet counts as the folder it would be made in, which
	// for a folder of /etc or /var/lib is root's.
	for _, dir := range dirs {
		if _, statErr := os.Stat(dir); errors.Is(statErr, fs.ErrNotExist) {
			return fmt.Errorf(
				"%s does not exist: install Seed again, or create it for the account that runs Seed: %w",
				dir,
				err,
			)
		}
	}
	return err
}

// makeDirs creates dir and what is missing above it. The function it returns
// removes those again that are still empty.
func makeDirs(dir string) (func(), error) {
	var made []string
	for missing := dir; ; missing = filepath.Dir(missing) {
		if _, err := os.Lstat(missing); !errors.Is(err, fs.ErrNotExist) {
			break
		}
		made = append(made, missing)
	}
	err := os.MkdirAll(dir, privateDirMode)
	return func() {
		for _, path := range made {
			if os.Remove(path) != nil {
				return
			}
		}
	}, err
}

// operatorFile is an archive the administrator asked for, opened with their
// rights and written after the process has given them up.
type operatorFile struct {
	*os.File

	path string
}

// createOperatorFile creates path, which must not exist, so that only the
// operator and the system's administrators can open it: a support bundle
// describes the host and a backup holds its keys. Without a path the archive is
// named stem, with a number behind it if that is taken: two can be made within
// the second that stem names.
func createOperatorFile(path, stem string) (operatorFile, error) {
	if path == "" {
		file, made, err := securedir.CreateNextFile(stem, archiveSuffix, serviceDirs())
		if err != nil {
			return operatorFile{}, fmt.Errorf("create %s: %w", stem+archiveSuffix, err)
		}
		return operatorFile{File: file, path: made}, nil
	}
	file, err := securedir.CreateFile(path, serviceDirs())
	if err != nil {
		return operatorFile{}, fmt.Errorf("create %s: %w", path, err)
	}
	return operatorFile{File: file, path: path}, nil
}

// finish closes the file and says which one a failure is about. After a failure
// it leaves none behind, or an empty one where the service's account may not
// remove it: nobody must take a truncated archive for a complete one.
func (f operatorFile) finish(err error) error {
	if err == nil {
		if err = f.Close(); err == nil {
			return nil
		}
	}
	err = fmt.Errorf("write %s: %w", f.path, err)
	cut := f.Truncate(0)
	_ = f.Close()
	if os.Remove(f.path) == nil {
		return err
	}
	return errors.Join(fmt.Errorf("%w (delete the unfinished %s)", err, f.path), cut)
}
