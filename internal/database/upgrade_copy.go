package database

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/pressly/goose/v3"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"

	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/support"
	"github.com/MustardSeedNetworks/seed/internal/version"
)

// upgradeCopyMark sits between a database's name and the schema versions in
// the name of its copy: seed.db.before-upgrade-46-to-48-<timestamp>.tar.gz. A
// second copy with that name has -2 after the timestamp.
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
	// most: need is an upper bound, because the exact amount is not known.
	most bool
	// copied is the copy from before an update that was cut off part way.
	copied string
}

// undoSpaceError is a disk on which the update could not be undone once the
// database has changed.
type undoSpaceError struct{ *update.NoRoomError }

func (e *undoSpaceError) Error() string {
	return "this update could not be undone after changing the database: " + e.NoRoomError.Error()
}

func (e *undoSpaceError) Unwrap() error { return e.NoRoomError }

func (e *copySpaceError) Error() string {
	needs, bound := "needs", "at least"
	if e.most {
		needs, bound = "can need", "up to"
	}
	return fmt.Sprintf(
		"updating the database %s %d MB free and %d MB is free: free %s %d MB more",
		needs,
		megabytesNeeded(e.need),
		e.free/megabyte,
		bound,
		megabytesNeeded(e.need)-e.free/megabyte,
	)
}

const (
	kilobyte = 1 << 10
	megabyte = 1 << 20
)

// megabytesNeeded rounds up, so freeing the amount named is enough.
func megabytesNeeded(n uint64) uint64 { return (n + megabyte - 1) / megabyte }

// upgradeCopier copies a database before migrations change it.
type upgradeCopier struct {
	path    string // the database file
	uriPath string // path, encoded for a SQLite URI
	free    func(dir string) (uint64, error)
	now     time.Time
	// ran is when a Seed last started on the database, zero unless that was
	// after its last migration.
	ran time.Time
	// reached is when the database got to its schema.
	reached time.Time

	copies   uint64                   // what the copy needs
	room     uint64                   // what the migrations need after it
	most     bool                     // copies and room are upper bounds
	progress Progress                 // may be nil
	undoRoom func(grows uint64) error // may be nil

	measureLimit time.Duration
}

func newUpgradeCopier(path string) upgradeCopier {
	return upgradeCopier{
		path: path, uriPath: sqliteURIPath(path), free: freeSpace, now: time.Now(), measureLimit: measureLimit,
	}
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

// copiesAtOnce: for a moment there are the rows, and the archive made of them,
// which is no larger.
const copiesAtOnce = 2

// withRoom learns what the copy and the migrations after version from need, and
// refuses if that does not fit. The size of the whole database often answers it.
// If not, counting pages does, unless long rows make the count uncertain. Only
// then is every page read, which can take longer than an update waits.
func (c upgradeCopier) withRoom(
	ctx context.Context, conn *sql.DB, provider *goose.Provider, from int64,
) (upgradeCopier, error) {
	ctx, cancel := context.WithTimeout(ctx, c.measureLimit)
	defer cancel()
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return c, fmt.Errorf("read the schema: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	objects, err := schemaObjects(ctx, tx, ownObjects)
	if err != nil {
		return c, err
	}
	needing := func(sizes storedSizes) (upgradeCopier, error) {
		needs := c
		needs.copies = copiesAtOnce * sizes.of(objects, schemaObject.hasRows)
		var roomErr error
		if needs.room, roomErr = roomForMigrations(provider, from, objects, sizes); roomErr != nil {
			return needs, roomErr
		}
		needs.most = sizes.loose > 0
		return needs, needs.requireSpaceFor(from)
	}

	beginStep(ctx, c.progress, "measuring the database before updating it")
	stored, err := storedBytes(ctx, tx)
	if err != nil {
		return c, err
	}
	most, refused := needing(storedSizes{loose: stored})
	if !isNoRoom(refused) {
		return most, refused
	}
	counted, err := countPages(ctx, tx, stored, c.progress)
	switch {
	case err == nil:
		most, refused = needing(counted)
		if !isNoRoom(refused) {
			return most, refused
		}
		if _, atLeast := needing(storedSizes{byName: counted.byName}); atLeast != nil {
			return most, refused
		}
	case ctx.Err() != nil:
		return most, cmp.Or(ifTimeLeft(ctx, err), refused)
	default:
		logging.GetLogger().
			WarnContext(ctx, "Could not count the pages of the database, so every page is read", "error", err)
	}
	read, err := readPages(ctx, tx, objects, c.progress)
	if err != nil {
		return most, cmp.Or(ifTimeLeft(ctx, err), refused)
	}
	return needing(read)
}

func isNoRoom(err error) bool {
	_, forCopy := errors.AsType[*copySpaceError](err)
	_, forUndo := errors.AsType[*undoSpaceError](err)
	return forCopy || forUndo
}

// ifTimeLeft is err, or nil when the time for it was up.
func ifTimeLeft(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil
	}
	return err
}

// requireSpaceFor is requireSpace for an upgrade from version from, which may be
// one that was cut off.
func (c upgradeCopier) requireSpaceFor(from int64) error {
	earlier, err := c.existing()
	if err != nil {
		return err
	}
	if first, newest := interrupted(earlier, from, c.reached); c.finishes(first, newest) {
		return c.requireSpaceToFinish(newest.name)
	}
	return c.requireSpace(c.copies)
}

// finishes reports whether an interrupted upgrade goes on with the newest of its
// copies: nothing was written since, because no Seed has run.
func (c upgradeCopier) finishes(first string, newest upgradeCopy) bool {
	return first != "" && !c.ran.After(newest.at)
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
	first, newest := interrupted(earlier, from, c.reached)
	if c.finishes(first, newest) {
		logging.GetLogger().
			InfoContext(ctx, "Finishing an interrupted database upgrade; the copy from before it is kept", "copy", newest.name)
		return newest.name, c.requireSpaceToFinish(newest.name)
	}

	if err = c.removeParts(); err != nil {
		return "", err
	}
	defer func() { _ = c.removeParts() }()
	beginStep(ctx, c.progress, "copying the database before updating it")
	if err = c.copyRows(ctx); err != nil {
		return "", err
	}
	archive := freeName(
		fmt.Sprintf("%s%s%d-to-%d-%s", c.path, upgradeCopyMark, from, to, c.now.UTC().Format(upgradeCopyTime)),
		upgradeCopySuffix, []string{""})
	beginStep(ctx, c.progress, "packing the copy of the database")
	if err = c.writeArchive(ctx, archive); err != nil {
		return "", err
	}
	logging.GetLogger().InfoContext(ctx, "Copied the database before upgrading it",
		"copy", archive, "without_rows_of", tablesWithoutRowsInUpgradeCopy())

	c.remove(
		ctx,
		slices.DeleteFunc(earlier, func(made upgradeCopy) bool { return made.name == first }),
	)
	return archive, nil
}

// upgradeCopy is a finished copy, for an upgrade from one schema version to
// another.
type upgradeCopy struct {
	name     string
	from, to int64
	at       time.Time
	// number is above 1 for a copy whose name was taken.
	number int
}

func byAge(a, b upgradeCopy) int {
	return cmp.Or(a.at.Compare(b.at), cmp.Compare(a.number, b.number))
}

// interrupted finds the copies of an upgrade that stopped at schema version
// from: the one from before it began, and the newest. Without such an upgrade
// first is "". A copy of an earlier schema that was made after the database had
// reached from is of another one, which a restored backup has replaced.
func interrupted(copies []upgradeCopy, from int64, reached time.Time) (string, upgradeCopy) {
	var first string
	var newest upgradeCopy
	lowest := from
	for _, made := range copies {
		if made.from > from || from >= made.to || made.from < from && made.at.After(reached) {
			continue
		}
		if made.from < lowest {
			first, lowest = made.name, made.from
		}
		if byAge(made, newest) > 0 {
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
	if first, _ := interrupted(copies, made.from, c.reached); first != "" {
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

// existing lists the finished copies beside the database, the oldest first.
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
	slices.SortFunc(copies, byAge)
	return copies, nil
}

// parse reads what a copy's name says about it.
func (c upgradeCopier) parse(name string) (upgradeCopy, bool) {
	rest, isCopy := strings.CutPrefix(filepath.Base(name), filepath.Base(c.path)+upgradeCopyMark)
	rest, isArchive := strings.CutSuffix(rest, upgradeCopySuffix)
	// from, "to", to, timestamp and the number, which is 1 for a name without one.
	// A name with more is one that a person gave a copy to keep it.
	fields := append(strings.Split(rest, "-"), "1")
	if !isCopy || !isArchive || len(fields) < 5 || len(fields) > 6 || fields[1] != "to" {
		return upgradeCopy{}, false
	}
	from, fromErr := strconv.ParseInt(fields[0], 10, 64)
	to, toErr := strconv.ParseInt(fields[2], 10, 64)
	at, atErr := time.Parse(upgradeCopyTime, fields[3])
	number, numberErr := strconv.Atoi(fields[4])
	return upgradeCopy{name: name, from: from, to: to, at: at, number: number},
		errors.Join(fromErr, toErr, atErr, numberErr) == nil
}

func (c upgradeCopier) removeParts() error {
	for _, mark := range []string{copyRowsMark, copyArchiveMark} {
		if err := os.Remove(c.path + mark); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove an unfinished copy: %w", err)
		}
	}
	return nil
}

// Every row goes into several indexes at once, for which SQLite's own 2 MB made
// the copy five times slower. It gets a share of the free memory, because a system
// that runs out ends Seed, and the update would be undone each time.
const (
	leastCopyMemory = 2 * megabyte
	mostCopyMemory  = 256 * megabyte
	copyMemoryShare = 8
)

func copyMemory(available uint64) uint64 {
	return min(max(available/copyMemoryShare, leastCopyMemory), mostCopyMemory)
}

// availableMemory is what the system can give out without swapping, or 0 when it
// does not say.
func availableMemory(ctx context.Context) uint64 {
	memory, err := mem.VirtualMemoryWithContext(ctx)
	if err != nil {
		logging.GetLogger().
			WarnContext(ctx, "Could not read the free memory; copying the database with little", "error", err)
		return 0
	}
	return memory.Available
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
		"?_pragma=journal_mode(OFF)&_pragma=synchronous(OFF)&_pragma=foreign_keys(0)" +
		fmt.Sprintf("&_pragma=cache_size(-%d)", copyMemory(availableMemory(ctx))/kilobyte))
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	stop, err := reportRows(ctx, conn, c.progress, func() {
		beginStep(ctx, c.progress, "saving the copy of the database")
	})
	if err != nil {
		return err
	}
	defer stop()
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
	if err = c.requireSpace(c.copies); err != nil {
		return err
	}
	if err = copyObjects(ctx, tx, objects); err != nil {
		return fmt.Errorf("copy the database: %w", err)
	}
	if err = copySchemaMark(ctx, tx); err != nil {
		return fmt.Errorf("copy the database: %w", err)
	}
	beginStep(ctx, c.progress, "checking the copy of the database")
	if err = checkCopy(ctx, tx, objects, c.progress); err != nil {
		return fmt.Errorf("check the copy of the database: %w", err)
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
// diskReserve to spare. Undoing an update comes first: it needs more, and its
// refusal is the one the updater hears of.
func (c upgradeCopier) requireSpace(copies uint64) error {
	if c.undoRoom != nil {
		err := c.undoRoom(copies + c.room)
		if noRoom, ok := errors.AsType[*update.NoRoomError](err); ok {
			return &undoSpaceError{noRoom}
		}
		if err != nil {
			return err
		}
	}
	free, err := c.free(filepath.Dir(c.path))
	if err != nil {
		return err
	}
	if need := copies + c.room + diskReserve; free < need {
		return &copySpaceError{need: need, free: free, most: c.most}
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

func createObjects(ctx context.Context, tx *sql.Tx, objects []schemaObject) error {
	for _, o := range objects {
		if _, err := tx.ExecContext(ctx, o.sql); err != nil {
			return fmt.Errorf("create %s: %w", o.name, err)
		}
	}
	return nil
}

// copyObjects expects tables first. The indexes are there before the rows, which
// takes longer than building each at the end: that is one statement for a whole
// table, and an update hears nothing from it. The triggers come last, or the
// rows would set them off.
func copyObjects(ctx context.Context, tx *sql.Tx, objects []schemaObject) error {
	// SQLite creates its own tables: sqlite_sequence with the first
	// AUTOINCREMENT table.
	numbered := slices.ContainsFunc(objects, func(o schemaObject) bool { return o.name == "sqlite_sequence" })
	var before, triggers []schemaObject
	for _, o := range objects {
		switch {
		case strings.HasPrefix(o.name, "sqlite_"):
		case o.kind == "trigger":
			triggers = append(triggers, o)
		default:
			before = append(before, o)
		}
	}
	if err := createObjects(ctx, tx, before); err != nil {
		return err
	}
	for _, o := range before {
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
	if err := createObjects(ctx, tx, triggers); err != nil {
		return err
	}
	if !numbered {
		return nil
	}
	// Row numbers carry on where they were, for the emptied tables too.
	_, err := tx.ExecContext(ctx, `DELETE FROM main.sqlite_sequence;
		INSERT INTO main.sqlite_sequence (name, seq) SELECT name, seq FROM src.sqlite_sequence`)
	return err
}

// copySchemaMark takes over which Seed may open the database.
func copySchemaMark(ctx context.Context, tx *sql.Tx) error {
	var oldest int64
	if err := tx.QueryRowContext(ctx, "PRAGMA src.user_version").Scan(&oldest); err != nil {
		return err
	}
	// A pragma takes no parameters.
	_, err := tx.ExecContext(ctx, "PRAGMA main.user_version = "+strconv.FormatInt(oldest, 10))
	return err
}

// checkCopy compares the number of rows of each table that is copied.
func checkCopy(ctx context.Context, tx *sql.Tx, objects []schemaObject, p Progress) error {
	for _, o := range objects {
		if o.kind != "table" || !o.hasRows() || strings.HasPrefix(o.name, "sqlite_") {
			continue
		}
		want, err := countRows(ctx, tx, "src", o.name, p)
		if err != nil {
			return fmt.Errorf("count %s: %w", o.name, err)
		}
		got, err := countRows(ctx, tx, "main", o.name, p)
		if err != nil {
			return fmt.Errorf("count %s: %w", o.name, err)
		}
		if got != want {
			return fmt.Errorf("%s has %d rows and its copy has %d", o.name, want, got)
		}
	}
	return nil
}

// countStatement has SQLite write the statement that counts the next rows of a
// table, or all of one that has no row numbers.
const countStatement = `
	SELECT printf(CASE wr WHEN 1
		THEN 'SELECT count(*), NULL FROM %s."%w" WHERE ?1 IS NOT NULL'
		ELSE 'SELECT count(*), max(at) FROM
			(SELECT rowid AS at FROM %s."%w" WHERE rowid > ?1 ORDER BY rowid LIMIT 20000)'
		END, schema, name)
	FROM pragma_table_list WHERE schema = ?1 AND name = ?2`

// countRows counts in portions, because one count of a large table is silent.
// Reading the copy also pushes its unsaved pages out to the disk.
func countRows(ctx context.Context, tx *sql.Tx, schema, table string, p Progress) (int64, error) {
	var query string
	if err := tx.QueryRowContext(ctx, countStatement, schema, table).Scan(&query); err != nil {
		return 0, err
	}
	next, err := tx.PrepareContext(ctx, query)
	if err != nil {
		return 0, err
	}
	defer func() { _ = next.Close() }()
	var count int64
	last := sql.NullInt64{Int64: math.MinInt64, Valid: true}
	for last.Valid {
		var portion int64
		if err = next.QueryRowContext(ctx, last.Int64).Scan(&portion, &last); err != nil {
			return 0, err
		}
		count += portion
		advance(p)
	}
	return count, nil
}

// writeArchive packs the copied rows as a seed backup under its final name,
// which appears only once the archive is complete and on disk.
func (c upgradeCopier) writeArchive(ctx context.Context, archive string) error {
	part := c.path + copyArchiveMark
	file, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_EXCL, dbFileMode)
	if err != nil {
		return fmt.Errorf("create the database copy: %w", err)
	}
	member := support.Member{Entry: support.EntryDatabase, Path: c.path + copyRowsMark}
	origin := support.Origin{SeedVersion: version.GetVersion(), BeforeUpgrade: true}
	writeErr := support.Backup(&reportWrites{file: file, p: c.progress}, []support.Member{member}, origin, c.now)
	beginStep(ctx, c.progress, "saving the packed copy of the database")
	if err = errors.Join(writeErr, file.Sync(), file.Close()); err != nil {
		return fmt.Errorf("write the database copy: %w", err)
	}
	if err = os.Rename(part, archive); err != nil {
		return fmt.Errorf("write the database copy: %w", err)
	}
	return SyncDir(filepath.Dir(archive))
}

// SyncDir makes a rename in dir survive a power loss. Windows has no such call.
func SyncDir(dir string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	d, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("put %s on the disk: %w", dir, err)
	}
	if err = errors.Join(d.Sync(), d.Close()); err != nil {
		return fmt.Errorf("put %s on the disk: %w", dir, err)
	}
	return nil
}
