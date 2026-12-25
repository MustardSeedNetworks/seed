package database

import (
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"

	"github.com/pressly/goose/v3"
)

// migrationWrites is how often a migration that rebuilds a table writes its
// size: the new rows and the overwritten old ones to the write-ahead log, and
// the new rows to the database. Until Seed has started the log is not written
// back, so the logs of all pending migrations are on the disk together.
const migrationWrites = 3

var (
	sqlComment = regexp.MustCompile(`--[^\n]*`)
	sqlWord    = regexp.MustCompile(`\w+`)
	// onlyReads is the line in which a migration states the tables that it names
	// and does not write to, so that they need no room.
	onlyReads = regexp.MustCompile(`(?m)^-- reads: (.+)$`)
	// unreported is the line of a migration that runs without reporting its
	// rows. SQLite empties a table at once then, and row by row otherwise.
	unreported = regexp.MustCompile(`(?m)^-- unreported: \S.*$`)
)

func migrationText(source *goose.Source) (string, error) {
	data, err := fs.ReadFile(migrationsFS, path.Join("migrations", path.Base(source.Path)))
	if err != nil {
		return "", fmt.Errorf("read a migration: %w", err)
	}
	return string(data), nil
}

// upHalf is what a migration runs to go up.
func upHalf(migration string) string {
	_, up, _ := strings.Cut(migration, "-- +goose Up\n")
	up, _, _ = strings.Cut(up, "-- +goose Down")
	return up
}

// namesWritten are the words of a migration's Up half, the tables and indexes
// that it writes to among them.
func namesWritten(migration string) map[string]bool {
	up := upHalf(migration)
	names := map[string]bool{}
	for _, word := range sqlWord.FindAllString(sqlComment.ReplaceAllString(up, ""), -1) {
		names[word] = true
	}
	for _, line := range onlyReads.FindAllStringSubmatch(up, -1) {
		for _, table := range sqlWord.FindAllString(line[1], -1) {
			delete(names, table)
		}
	}
	return names
}

// roomForMigrations is the disk space the migrations after version from can
// take: what each of them names among objects, as often as it may write it.
func roomForMigrations(
	provider *goose.Provider, from int64, objects []schemaObject, sizes storedSizes,
) (uint64, error) {
	var room uint64
	for _, source := range provider.ListSources() {
		if source.Version <= from {
			continue
		}
		text, err := migrationText(source)
		if err != nil {
			return 0, err
		}
		written := namesWritten(text)
		room += migrationWrites * sizes.of(objects, func(o schemaObject) bool {
			return written[o.name] || written[o.table]
		})
	}
	return room, nil
}
