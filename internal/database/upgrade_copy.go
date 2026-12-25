package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/disk"

	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/support"
	"github.com/MustardSeedNetworks/seed/internal/version"
)

// upgradeCopyMark sits between a database's name and the schema versions in
// the name of its copy: seed.db.before-upgrade-46-to-48-<timestamp>.tar.gz.
const (
	upgradeCopyMark   = ".before-upgrade-"
	upgradeCopySuffix = ".tar.gz"
	upgradeCopyTime   = "20060102T150405Z"
	copyRowsMark      = upgradeCopyMark + "rows.part"
	copyArchiveMark   = upgradeCopyMark + "archive.part"
)

// tablesWithoutRowsInUpgradeCopy are the raw measurements. They are most of a
// large database, so copying them would stop an install whose database is
// larger than its free space from ever upgrading. Their rollups are copied.
func tablesWithoutRowsInUpgradeCopy() []string {
	return []string{
		"flow_records", "listener_events", "metric_samples", "probe_results", "snmp_observations",
		"metrics", // replaced by metric_samples in schema 53
	}
}

// copySpaceError is a disk with no room for the copy a migration needs first.
type copySpaceError struct {
	need, free uint64
	// copied is the copy from before an update that was cut off part way.
	copied string
}

func (e *copySpaceError) Error() string {
	return fmt.Sprintf(
		"updating the database needs %d MB free and %d MB is free: free at least %d MB more",
		megabytesNeeded(e.need),
		e.free/megabyte,
		megabytesNeeded(e.need)-e.free/megabyte,
	)
}

const megabyte = 1 << 20

// megabytesNeeded rounds up, so freeing the amount named is enough.
func megabytesNeeded(n uint64) uint64 { return (n + megabyte - 1) / megabyte }

// upgradeCopier copies a database before migrations change it.
type upgradeCopier struct {
	path    string // the database file
	uriPath string // path, encoded for a SQLite URI
	free    func(dir string) (uint64, error)
	now     time.Time
	room    uint64 // what the migrations need after the copy
	// ran is when a Seed last started on the database, zero unless that was
	// after its last migration.
	ran time.Time
}

func newUpgradeCopier(path string) upgradeCopier {
	return upgradeCopier{path: path, uriPath: sqliteURIPath(path), free: freeSpace, now: time.Now()}
}

func freeSpace(dir string) (uint64, error) {
	usage, err := disk.Usage(dir)
	if err != nil {
		return 0, fmt.Errorf("read the free space of %s: %w", dir, err)
	}
	return usage.Free, nil
}

// sqliteURIPath encodes a file path for a SQLite URI: raw, a '#' starts a
// fragment and a '?' the query, so distinct paths opened one file (#2906).
// Clean folds a leading "//", which would otherwise parse as a URI authority.
func sqliteURIPath(path string) string {
	return (&url.URL{Path: filepath.ToSlash(filepath.Clean(path))}).EscapedPath()
}

// copyBefore keeps the database as it is at schema version from, in an
// archive 'seed restore' of the version that wrote it accepts, and returns the
// archive's path. It keeps one copy: the newest, except that an upgrade that
// stopped part way keeps the copy from before it began, the one that surely
// suits the previous version. If a Seed has run since then, as when an
// installer put the previous version back, the first copy lacks what that one
// wrote: it makes another, and keepOnly removes the first after the upgrade.
func (c upgradeCopier) copyBefore(ctx context.Context, from, to int64) (string, error) {
	earlier, err := c.existing()
	if err != nil {
		return "", err
	}
	first, newest := interrupted(earlier, from)
	if first != "" && !c.ran.After(newest.at) {
		logging.GetLogger().
			InfoContext(ctx, "Finishing an interrupted database upgrade; the copy from before it is kept", "copy", newest.name)
		return newest.name, c.requireSpaceToFinish(newest.name)
	}

	if err = c.removeParts(); err != nil {
		return "", err
	}
	defer func() { _ = c.removeParts() }()
	if err = c.copyRows(ctx); err != nil {
		return "", err
	}
	archive := fmt.Sprintf("%s%s%d-to-%d-%s%s",
		c.path, upgradeCopyMark, from, to, c.now.UTC().Format(upgradeCopyTime), upgradeCopySuffix)
	if err = c.writeArchive(archive); err != nil {
		return "", err
	}
	logging.GetLogger().InfoContext(ctx, "Copied the database before upgrading it",
		"copy", archive, "without_rows_of", tablesWithoutRowsInUpgradeCopy())

	c.remove(
		ctx,
		slices.DeleteFunc(earlier, func(made upgradeCopy) bool { return made.name == archive || made.name == first }),
	)
	return archive, nil
}

// upgradeCopy is a finished copy, for an upgrade from one schema version to
// another.
type upgradeCopy struct {
	name     string
	from, to int64
	at       time.Time
}

// interrupted finds the copies of an upgrade that stopped at schema version
// from: the one from before it began, and the newest. Without such an upgrade
// first is "".
func interrupted(copies []upgradeCopy, from int64) (string, upgradeCopy) {
	var first string
	var newest upgradeCopy
	lowest := from
	for _, made := range copies {
		if made.from > from || from >= made.to {
			continue
		}
		if made.from < lowest {
			first, lowest = made.name, made.from
		}
		if made.at.After(newest.at) {
			newest = made
		}
	}
	return first, newest
}

// describe says what is in archive, and in the first copy when there is one from
// before it.
func (c upgradeCopier) describe(ctx context.Context, archive string) string {
	copies, err := c.existing()
	if err != nil {
		logging.GetLogger().WarnContext(ctx, "Earlier copies of the database could not be listed", "error", err)
	}
	made, _ := c.parse(archive)
	if first, _ := interrupted(copies, made.from); first != "" {
		return fmt.Sprintf(
			"%s holds the database from before this upgrade began; %s also holds what Seed wrote after that",
			first,
			archive,
		)
	}
	return archive + " holds the database from before this upgrade"
}

// keepOnly removes every copy but archive, once the upgrade it was made for has
// succeeded.
func (c upgradeCopier) keepOnly(ctx context.Context, archive string) {
	copies, err := c.existing()
	if err != nil {
		logging.GetLogger().WarnContext(ctx, "Older copies of the database could not be removed", "error", err)
		return
	}
	c.remove(ctx, slices.DeleteFunc(copies, func(made upgradeCopy) bool { return made.name == archive }))
}

func (c upgradeCopier) remove(ctx context.Context, copies []upgradeCopy) {
	for _, made := range copies {
		if removeErr := os.Remove(made.name); removeErr != nil {
			logging.GetLogger().
				WarnContext(ctx, "An older copy of the database could not be removed", "copy", made.name, "error", removeErr)
		}
	}
}

// existing lists the finished copies beside the database.
func (c upgradeCopier) existing() ([]upgradeCopy, error) {
	dir := filepath.Dir(c.path)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("look for earlier copies: %w", err)
	}
	var copies []upgradeCopy
	for _, entry := range entries {
		if made, ok := c.parse(filepath.Join(dir, entry.Name())); ok {
			copies = append(copies, made)
		}
	}
	return copies, nil
}

// parse reads what a copy's name says about it.
func (c upgradeCopier) parse(name string) (upgradeCopy, bool) {
	rest, isCopy := strings.CutPrefix(filepath.Base(name), filepath.Base(c.path)+upgradeCopyMark)
	rest, isArchive := strings.CutSuffix(rest, upgradeCopySuffix)
	fields := strings.Split(rest, "-") // from, "to", to, timestamp
	if !isCopy || !isArchive || len(fields) != 4 || fields[1] != "to" {
		return upgradeCopy{}, false
	}
	from, fromErr := strconv.ParseInt(fields[0], 10, 64)
	to, toErr := strconv.ParseInt(fields[2], 10, 64)
	at, atErr := time.Parse(upgradeCopyTime, fields[3])
	return upgradeCopy{name: name, from: from, to: to, at: at}, errors.Join(fromErr, toErr, atErr) == nil
}

func (c upgradeCopier) removeParts() error {
	for _, mark := range []string{copyRowsMark, copyArchiveMark} {
		if err := os.Remove(c.path + mark); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove an unfinished copy: %w", err)
		}
	}
	return nil
}

// copyRows writes the copy as a database file: the whole schema, and the rows
// of every table except the raw measurements, read in one transaction.
func (c upgradeCopier) copyRows(ctx context.Context) error {
	part := c.path + copyRowsMark
	// SQLite would create the file with the umask's mode.
	file, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_EXCL, dbFileMode)
	if err != nil {
		return fmt.Errorf("create the database copy: %w", err)
	}
	if err = file.Close(); err != nil {
		return fmt.Errorf("create the database copy: %w", err)
	}
	// The file is thrown away unless it is finished, so it needs no journal.
	conn, err := openHandle("file:" + sqliteURIPath(part) +
		"?_pragma=journal_mode(OFF)&_pragma=synchronous(OFF)&_pragma=foreign_keys(0)")
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	if _, err = conn.ExecContext(ctx, "ATTACH DATABASE ? AS src", "file:"+c.uriPath+"?mode=ro"); err != nil {
		return fmt.Errorf("read the database to copy it: %w", err)
	}

	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("copy the database: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	objects, err := schemaObjects(ctx, tx, srcObjects)
	if err != nil {
		return err
	}
	size, err := storedSize(ctx, tx, "src", slices.DeleteFunc(slices.Clone(objects), func(o schemaObject) bool {
		return !o.hasRows()
	}))
	if err != nil {
		return err
	}
	// For a moment there are two copies: the rows, and the archive made of them,
	// which is no larger.
	if err = c.requireSpace(size + size); err != nil {
		return err
	}
	if err = copyObjects(ctx, tx, objects); err != nil {
		return fmt.Errorf("copy the database: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("copy the database: %w", err)
	}
	return nil
}

// schemaObject is a table, index, view or trigger. sql is empty for an index
// SQLite makes itself.
type schemaObject struct {
	kind, name, table, sql string
}

func (o schemaObject) hasRows() bool {
	return !slices.Contains(tablesWithoutRowsInUpgradeCopy(), o.table)
}

// The objects of the database itself and of an attached one, tables first.
const (
	ownObjects = `SELECT type, name, tbl_name, COALESCE(sql, '') FROM main.sqlite_schema
		ORDER BY type = 'table' DESC, rowid`
	srcObjects = `SELECT type, name, tbl_name, COALESCE(sql, '') FROM src.sqlite_schema
		ORDER BY type = 'table' DESC, rowid`
)

func schemaObjects(ctx context.Context, tx *sql.Tx, query string) ([]schemaObject, error) {
	rows, err := tx.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("read the schema: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var objects []schemaObject
	for rows.Next() {
		var o schemaObject
		if err = rows.Scan(&o.kind, &o.name, &o.table, &o.sql); err != nil {
			return nil, fmt.Errorf("read the schema: %w", err)
		}
		objects = append(objects, o)
	}
	return objects, rows.Err()
}

// requireSpace refuses unless the copies and what the migrations need fit, with
// diskReserve to spare.
func (c upgradeCopier) requireSpace(copies uint64) error {
	free, err := c.free(filepath.Dir(c.path))
	if err != nil {
		return err
	}
	if need := copies + c.room + diskReserve; free < need {
		return &copySpaceError{need: need, free: free}
	}
	return nil
}

// requireSpaceToFinish is requireSpace for an upgrade that was cut off. What it
// left in the write-ahead log takes some of the space already.
func (c upgradeCopier) requireSpaceToFinish(archive string) error {
	logged, err := fileSize(c.path + walSuffix)
	if err != nil {
		return err
	}
	if logged > 0 {
		c.room -= min(c.room, uint64(logged))
	}
	err = c.requireSpace(0)
	if noRoom, ok := errors.AsType[*copySpaceError](err); ok {
		noRoom.copied = archive
	}
	return err
}

// insertStatement has SQLite write the statement that copies one table, so the
// names in it are quoted by SQLite's own rule (%w).
const insertStatement = `
	SELECT printf('INSERT INTO main."%w" (%s) SELECT %s FROM src."%w"', ?1, columns, columns, ?1)
	FROM (SELECT group_concat(printf('"%w"', name), ', ') AS columns FROM pragma_table_info(?1, 'src'))`

// copyObjects expects tables first, so each index is built over the rows.
func copyObjects(ctx context.Context, tx *sql.Tx, objects []schemaObject) error {
	numbered := false
	for _, o := range objects {
		// SQLite creates its own tables: sqlite_sequence with the first
		// AUTOINCREMENT table.
		if strings.HasPrefix(o.name, "sqlite_") {
			numbered = numbered || o.name == "sqlite_sequence"
			continue
		}
		if _, err := tx.ExecContext(ctx, o.sql); err != nil {
			return fmt.Errorf("create %s: %w", o.name, err)
		}
		if o.kind != "table" || !o.hasRows() {
			continue
		}
		var insert string
		if err := tx.QueryRowContext(ctx, insertStatement, o.name).Scan(&insert); err != nil {
			return fmt.Errorf("copy %s: %w", o.name, err)
		}
		if _, err := tx.ExecContext(ctx, insert); err != nil {
			return fmt.Errorf("copy %s: %w", o.name, err)
		}
	}
	if !numbered {
		return nil
	}
	// Row numbers carry on where they were, for the emptied tables too.
	_, err := tx.ExecContext(ctx, `DELETE FROM main.sqlite_sequence;
		INSERT INTO main.sqlite_sequence (name, seq) SELECT name, seq FROM src.sqlite_sequence`)
	return err
}

// writeArchive packs the copied rows as a seed backup under its final name,
// which appears only once the archive is complete and on disk.
func (c upgradeCopier) writeArchive(archive string) error {
	part := c.path + copyArchiveMark
	file, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_EXCL, dbFileMode)
	if err != nil {
		return fmt.Errorf("create the database copy: %w", err)
	}
	member := support.Member{Entry: support.EntryDatabase, Path: c.path + copyRowsMark}
	origin := support.Origin{SeedVersion: version.GetVersion(), BeforeUpgrade: true}
	writeErr := support.Backup(io.Writer(file), []support.Member{member}, origin, c.now)
	if err = errors.Join(writeErr, file.Sync(), file.Close()); err != nil {
		return fmt.Errorf("write the database copy: %w", err)
	}
	if err = os.Rename(part, archive); err != nil {
		return fmt.Errorf("write the database copy: %w", err)
	}
	return syncDir(filepath.Dir(archive))
}

// syncDir makes a rename in dir survive a power loss. Windows has no such call.
func syncDir(dir string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	d, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("write the database copy: %w", err)
	}
	if err = errors.Join(d.Sync(), d.Close()); err != nil {
		return fmt.Errorf("write the database copy: %w", err)
	}
	return nil
}
