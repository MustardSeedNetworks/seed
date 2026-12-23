package database

import (
	"context"
	"database/sql"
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
)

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
// take: what each of them names, as often as it may write it.
func roomForMigrations(ctx context.Context, conn *sql.DB, provider *goose.Provider, from int64) (uint64, error) {
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return 0, fmt.Errorf("read the schema: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	objects, err := schemaObjects(ctx, tx, ownObjects)
	if err != nil {
		return 0, err
	}
	var room uint64
	measured := map[string]uint64{}
	for _, source := range provider.ListSources() {
		if source.Version <= from {
			continue
		}
		data, readErr := fs.ReadFile(migrationsFS, path.Join("migrations", path.Base(source.Path)))
		if readErr != nil {
			return 0, fmt.Errorf("read a migration: %w", readErr)
		}
		written := namesWritten(string(data))
		for _, o := range objects {
			if !written[o.name] && !written[o.table] {
				continue
			}
			if _, known := measured[o.name]; !known {
				if measured[o.name], err = storedSize(ctx, tx, "main", []schemaObject{o}); err != nil {
					return 0, err
				}
			}
			room += measured[o.name] * migrationWrites
		}
	}
	return room, nil
}

// storedSize is the size of the tables and indexes among objects. It reads
// every page of them.
func storedSize(ctx context.Context, tx *sql.Tx, schema string, objects []schemaObject) (uint64, error) {
	var size uint64
	for _, o := range objects {
		if o.kind != "table" && o.kind != "index" {
			continue
		}
		var stored sql.NullInt64
		row := tx.QueryRowContext(
			ctx,
			"SELECT SUM(pgsize) FROM dbstat(?) WHERE aggregate = 1 AND name = ?",
			schema,
			o.name,
		)
		if err := row.Scan(&stored); err != nil {
			return 0, fmt.Errorf("measure %s: %w", o.name, err)
		}
		size += uint64(max(stored.Int64, 0))
	}
	return size, nil
}
