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
// to one new name stamped with now, and returns that name. -2, -3 and so on
// follow a stamp that is taken. The copy is a
// complete database: its write-ahead log keeps the name SQLite looks for.
//
// It deletes nothing and never replaces an earlier copy. When a file cannot be
// moved, those already moved are put back. The database file moves first, so
// an interruption leaves a log with no database, which [Open] refuses, rather
// than a database that opens without its latest commits.
//
// Nothing may have the database open.
func SetAside(path string, now time.Time) (string, error) {
	suffixes := []string{"", walSuffix, shmSuffix, journalSuffix}
	aside := freeName(path+".set-aside-"+now.UTC().Format("20060102T150405Z"), "", suffixes)

	var present []string
	for _, suffix := range suffixes {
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

// freeName is stem+ext, or the first of stem-2+ext, stem-3+ext and so on that no
// file has, with any of suffixes after it. The lock on the data directory keeps
// other Seed commands from taking the name before it is used.
func freeName(stem, ext string, suffixes []string) string {
	name := stem + ext
	taken := func(suffix string) bool {
		_, err := os.Lstat(name + suffix)
		return err == nil
	}
	for number := 2; slices.ContainsFunc(suffixes, taken); number++ {
		name = fmt.Sprintf("%s-%d%s", stem, number, ext)
	}
	return name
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
