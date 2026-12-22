package database

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"time"
)

// The files SQLite keeps beside a database. The write-ahead log and the
// journal hold data the main file does not have yet.
const (
	walSuffix     = "-wal"
	shmSuffix     = "-shm"
	journalSuffix = "-journal"
)

// ErrNoDatabase means there is no database file to set aside.
var ErrNoDatabase = errors.New("no database file")

// SetAside renames the database at path and the files SQLite keeps beside it
// to one new name stamped with now, and returns that name. The copy is a
// complete database: its write-ahead log keeps the name SQLite looks for.
//
// It deletes nothing and never replaces an earlier copy. When a file cannot be
// moved, those already moved are put back. The database file moves first, so
// an interruption leaves a log with no database, which [Open] refuses, rather
// than a database that opens without its latest commits.
//
// Nothing may have the database open.
func SetAside(path string, now time.Time) (string, error) {
	aside := path + ".set-aside-" + now.UTC().Format("20060102T150405Z")

	var present []string
	for _, suffix := range []string{"", walSuffix, shmSuffix, journalSuffix} {
		if _, err := os.Lstat(aside + suffix); err == nil {
			return "", fmt.Errorf("%s already exists", aside+suffix)
		}
		_, err := os.Lstat(path + suffix)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		present = append(present, suffix)
	}
	if len(present) == 0 {
		return "", fmt.Errorf("%w at %s", ErrNoDatabase, path)
	}

	for i, suffix := range present {
		if err := os.Rename(path+suffix, aside+suffix); err != nil {
			return "", errors.Join(err, putBack(path, aside, present[:i]))
		}
	}
	return aside, nil
}

// putBack undoes the renames of moved, the database file last for the reason
// [SetAside] moves it first.
func putBack(path, aside string, moved []string) error {
	var errs []error
	for _, suffix := range slices.Backward(moved) {
		if err := os.Rename(aside+suffix, path+suffix); err != nil {
			errs = append(errs, fmt.Errorf("put back: %w", err))
		}
	}
	return errors.Join(errs...)
}
