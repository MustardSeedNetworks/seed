package database

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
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
)

// onlyReadBy are tables that a migration names and does not write to.
func onlyReadBy(migration string) []string {
	if migration == "00053_metrics_compact.sql" {
		return []string{"metrics"}
	}
	return nil
}

// namesInMigration are the words of a migration's Up half, the tables and
// indexes it changes among them.
func namesInMigration(source string) ([]string, error) {
	data, err := fs.ReadFile(migrationsFS, path.Join("migrations", source))
	if err != nil {
		return nil, fmt.Errorf("read migration %s: %w", source, err)
	}
	up, _, _ := strings.Cut(string(data), "-- +goose Down")
	words := sqlWord.FindAllString(sqlComment.ReplaceAllString(up, ""), -1)
	return slices.DeleteFunc(words, func(word string) bool {
		return slices.Contains(onlyReadBy(source), word)
	}), nil
}

// roomForMigrations is the disk space the migrations after version from can
// take: what they name, as often as they may write it.
func roomForMigrations(ctx context.Context, conn *sql.DB, provider *goose.Provider, from int64) (uint64, error) {
	named := map[string]bool{}
	for _, source := range provider.ListSources() {
		if source.Version <= from {
			continue
		}
		names, err := namesInMigration(path.Base(source.Path))
		if err != nil {
			return 0, err
		}
		for _, name := range names {
			named[name] = true
		}
	}
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return 0, fmt.Errorf("read the schema: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	objects, err := schemaObjects(ctx, tx, ownObjects)
	if err != nil {
		return 0, err
	}
	size, err := storedSize(ctx, tx, "main", slices.DeleteFunc(objects, func(o schemaObject) bool {
		return !named[o.name] && !named[o.table]
	}))
	return size * migrationWrites, err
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
