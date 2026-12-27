// SPDX-License-Identifier: BUSL-1.1

package database

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// journalSuffixes name the files SQLite keeps beside a database while it is
// open, and leaves there when its process is killed.
func journalSuffixes() []string { return []string{"-wal", "-journal"} }

// ErrLinkedDatabase refuses a database, or a journal beside it, that is a link,
// has a second name or is no regular file. Root works on files here that the
// service account could have replaced, and must not read or change another file
// through them.
var ErrLinkedDatabase = errors.New("a link or not a regular file")

// heldDatabase is a database file and its journals, judged and kept open through
// handles, so that what was judged is what is read. SQLite opens the file by
// name, and [heldDatabase.recheck] says whether it got the same one.
//
// Close the SQLite connection first: closing another handle on a file drops the
// locks this process has on it.
type heldDatabase struct {
	path  string
	files map[string]*os.File // by suffix; the database itself is ""
}

// sideFiles are the names SQLite may add to a database's.
func sideFiles() []string { return append([]string{"-shm"}, journalSuffixes()...) }

// holdDatabase reports a missing database as [fs.ErrNotExist], and one that must
// not be opened as [ErrLinkedDatabase].
func holdDatabase(path string) (*heldDatabase, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return holdIn(root, path)
}

// holdIn is holdDatabase for a file whose directory is open as root.
func holdIn(root *os.Root, path string) (*heldDatabase, error) {
	held := &heldDatabase{path: path, files: map[string]*os.File{}}
	for _, suffix := range append([]string{""}, sideFiles()...) {
		file, err := openRegular(root, filepath.Base(path)+suffix)
		if suffix != "" && errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			held.close()
			return nil, fmt.Errorf("%s: %w", path+suffix, err)
		}
		held.files[suffix] = file
	}
	return held, nil
}

// openRegular opens name for reading if it is a regular file with one name, and
// judges the opened file. It neither follows a link nor waits for a pipe.
func openRegular(root *os.Root, name string) (*os.File, error) {
	if info, err := root.Lstat(name); err != nil {
		return nil, err
	} else if !info.Mode().IsRegular() {
		return nil, ErrLinkedDatabase
	}
	file, err := root.OpenFile(name, os.O_RDONLY|openNoLink, 0)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err == nil && (!info.Mode().IsRegular() || !hasOneName(info)) {
		err = ErrLinkedDatabase
	}
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

// recheck is for the moment SQLite has opened the database and has changed
// nothing in it: the name must still lead to the file that was judged, and no link may
// lie where SQLite puts a journal.
func (h *heldDatabase) recheck() error {
	judged, err := h.files[""].Stat()
	if err != nil {
		return err
	}
	now, err := os.Lstat(h.path)
	if err != nil {
		return err
	}
	if !os.SameFile(judged, now) {
		return fmt.Errorf("%s was replaced: %w", h.path, ErrLinkedDatabase)
	}
	for _, suffix := range sideFiles() {
		info, statErr := os.Lstat(h.path + suffix)
		if statErr != nil && !errors.Is(statErr, fs.ErrNotExist) {
			return statErr
		}
		if statErr == nil && !info.Mode().IsRegular() {
			return fmt.Errorf("%s: %w", h.path+suffix, ErrLinkedDatabase)
		}
	}
	return nil
}

func (h *heldDatabase) close() {
	for _, file := range h.files {
		_ = file.Close()
	}
}

// changeHeld runs change on the database at path in one transaction. No process
// may have it open.
func changeHeld(ctx context.Context, path string, change func(tx *sql.Tx) error) error {
	held, err := holdDatabase(path)
	if err != nil {
		return err
	}
	defer held.close()
	conn, err := held.openToChange(ctx, "")
	if err != nil {
		return err
	}
	defer func() { _ = conn.close() }()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err = held.recheck(); err != nil {
		return err
	}
	if err = change(tx); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return conn.finish(ctx)
}

// changing is a connection that changes a held database. A write-ahead log that
// was there already, as a crash or a migration leaves it, stays there: writing it
// back can take as much room again, and whoever moves the database then moves
// its log too. Without one, the change ends up in the main file alone.
type changing struct {
	*sql.DB

	// reader is open while the log is to stay. The last connection to close
	// writes the log back, unless it can only read.
	reader *sql.DB
	path   string
}

// openToChange opens the database with pragmas on top of the usual ones.
func (h *heldDatabase) openToChange(ctx context.Context, pragmas string) (*changing, error) {
	logged, err := h.size("-wal")
	if err != nil {
		return nil, err
	}
	c := &changing{path: h.path}
	query := "mode=rw&_pragma=busy_timeout(5000)&_txlock=immediate" + pragmas
	if logged > 0 {
		query += "&_pragma=wal_autocheckpoint(0)"
		if c.reader, err = openFile(fileDSN(h.path, "mode=ro")); err != nil {
			return nil, err
		}
		if err = c.reader.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema").Scan(new(int)); err != nil {
			return nil, errors.Join(err, c.reader.Close())
		}
	}
	if c.DB, err = openFile(fileDSN(h.path, query)); err != nil {
		if c.reader != nil {
			_ = c.reader.Close()
		}
		return nil, err
	}
	return c, nil
}

// finish closes the database after its last change.
func (c *changing) finish(ctx context.Context) error {
	if c.reader == nil {
		if _, err := c.ExecContext(ctx, "PRAGMA main.wal_checkpoint(TRUNCATE)"); err != nil {
			return fmt.Errorf("checkpoint: %w", err)
		}
	}
	return c.close()
}

// finishWritten is finish for a change that must not leave what it replaced in a
// log that was there already: the log is written back and emptied if the disk has
// room for that, which it reports.
func (c *changing) finishWritten(ctx context.Context) (bool, error) {
	if c.reader != nil {
		err := roomForLog(ctx, c, c.path, freeSpace)
		if errors.Is(err, errNoRoomToWriteBack) {
			return false, c.close()
		}
		if err != nil {
			return false, err
		}
		if err = c.reader.Close(); err != nil {
			return false, err
		}
		c.reader = nil
	}
	return true, c.finish(ctx)
}

func (c *changing) close() error {
	err := c.Close()
	if c.reader == nil {
		return err
	}
	err = errors.Join(err, c.reader.Close())
	// The log's index, which a last connection that writes would remove.
	if removeErr := os.Remove(c.path + "-shm"); !errors.Is(removeErr, fs.ErrNotExist) {
		err = errors.Join(err, removeErr)
	}
	return err
}

// size is that of the database, or of the file beside it with suffix, 0 when
// there is none.
func (h *heldDatabase) size(suffix string) (int64, error) {
	file, ok := h.files[suffix]
	if !ok {
		return 0, nil
	}
	info, err := file.Stat()
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// readable is a database that can be read without writing anything beside it.
type readable struct {
	*heldDatabase

	dsn     string
	cleanup func()
}

// close follows the SQLite connection's.
func (r *readable) close() {
	r.heldDatabase.close()
	r.cleanup()
}

// NoRoomError is a disk without room for the working copy of a database, or for
// one that is restored.
type NoRoomError struct {
	Dir        string
	need, free uint64
	restored   bool
}

func (e *NoRoomError) Error() string {
	what := "a copy of the database to read"
	if e.restored {
		what = "the restored database"
	}
	return fmt.Sprintf("%s needs %d MB free in %s, and %d MB is free: free at least %d MB more",
		what, megabytesNeeded(e.need), e.Dir, e.free/megabyte, megabytesNeeded(e.need)-e.free/megabyte,
	)
}

// RequireRoomToRestore refuses, with a [NoRoomError], to put the database at path,
// with its log, into dir where that would fill the disk. The database there stays
// until the new one is complete. dir need not exist yet.
func RequireRoomToRestore(path, dir string) error { return requireRoomToRestore(path, dir, freeSpace) }

func requireRoomToRestore(path, dir string, free func(dir string) (uint64, error)) error {
	size, err := fileSize(path)
	if err != nil {
		return err
	}
	logged, err := fileSize(path + walSuffix)
	if err != nil {
		return err
	}
	disk := dir
	for {
		if _, err = os.Stat(disk); !errors.Is(err, fs.ErrNotExist) || filepath.Dir(disk) == disk {
			break
		}
		disk = filepath.Dir(disk)
	}
	available, err := free(disk)
	if err != nil {
		return err
	}
	if need := uint64(max(size+logged, 0)) + largeLog; available < need {
		return &NoRoomError{Dir: dir, need: need, free: available, restored: true}
	}
	return nil
}

// readableDatabase opens the database at path, which no process may have open,
// for reading. Where SQLite would have to write, because a journal is left to
// replay, it reads a private copy instead, made in workDir: a directory only the
// caller can write. A database that is in workDir already needs no copy for a
// write-ahead log: SQLite adds only an index beside it, which goes again.
func readableDatabase(path, workDir string) (*readable, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	held, err := holdDatabase(path)
	if err != nil {
		return nil, err
	}
	logged, logErr := held.size("-wal")
	unfinished, journalErr := held.size("-journal")
	if err = errors.Join(logErr, journalErr); err != nil {
		held.close()
		return nil, err
	}
	if logged == 0 && unfinished == 0 {
		return &readable{heldDatabase: held, dsn: fileDSN(path, "mode=ro&immutable=1"), cleanup: func() {}}, nil
	}
	if unfinished == 0 && isPrivate(path, workDir) {
		cleanup := func() {}
		if _, indexed := held.files["-shm"]; !indexed {
			cleanup = func() { _ = os.Remove(path + "-shm") }
		}
		return &readable{heldDatabase: held, dsn: fileDSN(path, "mode=ro"), cleanup: cleanup}, nil
	}
	defer held.close()
	if err = held.requireRoom(workDir, logged+unfinished); err != nil {
		return nil, err
	}

	work, err := newWorkingDir(workDir)
	if err != nil {
		return nil, err
	}
	copied, err := held.copyTo(work, filepath.Base(path))
	if err != nil {
		work.remove()
		return nil, err
	}
	return &readable{heldDatabase: copied, dsn: fileDSN(copied.path, "mode=rw"), cleanup: work.remove}, nil
}

// isPrivate reports whether path is inside workDir, and only the caller can
// write that.
func isPrivate(path, workDir string) bool {
	workDir, err := filepath.Abs(workDir)
	if err != nil {
		return false
	}
	inside, err := filepath.Rel(workDir, path)
	if err != nil || !filepath.IsLocal(inside) {
		return false
	}
	root, err := openWorkDir(workDir)
	if err != nil {
		return false
	}
	return root.Close() == nil
}

// requireRoom refuses to copy the database, with journals of that size, where
// that would fill the disk.
func (h *heldDatabase) requireRoom(dir string, journals int64) error {
	size, err := h.size("")
	if err != nil {
		return err
	}
	free, err := freeSpace(dir)
	if err != nil {
		return err
	}
	if need := uint64(max(size+journals, 0)) + largeLog; free < need {
		return &NoRoomError{Dir: dir, need: need, free: free}
	}
	return nil
}

// copyTo copies the database and its journals into work, from the open files.
func (h *heldDatabase) copyTo(work *workingDir, name string) (*heldDatabase, error) {
	for _, suffix := range append([]string{""}, journalSuffixes()...) {
		in, ok := h.files[suffix]
		if !ok {
			continue
		}
		out, err := work.root.OpenFile(name+suffix, os.O_WRONLY|os.O_CREATE|os.O_EXCL, dbFileMode)
		if err != nil {
			return nil, err
		}
		_, err = io.Copy(out, in)
		if err = errors.Join(err, out.Close()); err != nil {
			return nil, err
		}
	}
	return holdIn(work.root, filepath.Join(work.path, name))
}

const (
	workingCopyPrefix = ".seed-read-"
	workingDirMode    = 0o700
)

// workingDir is a new directory of the caller's own, held open.
type workingDir struct {
	path   string
	root   *os.Root
	remove func()
}

// openWorkDir opens workDir if only the caller can write it.
func openWorkDir(workDir string) (*os.Root, error) {
	root, err := os.OpenRoot(workDir)
	if err != nil {
		return nil, err
	}
	info, err := root.Stat(".")
	if err == nil && !onlyCallerWrites(info) {
		err = fmt.Errorf("%s can be written by another account", workDir)
	}
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	return root, nil
}

func newWorkingDir(workDir string) (*workingDir, error) {
	parent, err := openWorkDir(workDir)
	if err != nil {
		return nil, err
	}
	name := workingCopyPrefix + rand.Text()
	if err = parent.Mkdir(name, workingDirMode); err != nil {
		_ = parent.Close()
		return nil, err
	}
	root, err := parent.OpenRoot(name)
	if err != nil {
		return nil, errors.Join(err, parent.RemoveAll(name), parent.Close())
	}
	return &workingDir{path: filepath.Join(workDir, name), root: root, remove: func() {
		_ = root.Close()
		_ = parent.RemoveAll(name)
		_ = parent.Close()
	}}, nil
}

// RemoveWorkingCopies removes the working copies that a killed run left in
// workDir. They hold everything the database did. Call it while nothing else
// works there.
func RemoveWorkingCopies(workDir string) error {
	root, err := openWorkDir(workDir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return err
	}
	var problems []error
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), workingCopyPrefix) {
			problems = append(problems, root.RemoveAll(entry.Name()))
		}
	}
	return errors.Join(problems...)
}

func openFile(dsn string) (*sql.DB, error) {
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(1)
	return conn, nil
}

func fileDSN(path, query string) string { return "file:" + sqliteURIPath(path) + "?" + query }

type rowQuerier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func eachRow(ctx context.Context, q rowQuerier, scan func(*sql.Rows) error, query string) error {
	rows, err := q.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err = scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func exists(ctx context.Context, q rowQuerier, query string, args ...any) (bool, error) {
	var found bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (`+query+`)`, args...).Scan(&found)
	return found, err
}

// hasPasskeyNames reports whether the database is new enough to name passkeys.
func hasPasskeyNames(ctx context.Context, q rowQuerier) (bool, error) {
	return exists(ctx, q, `SELECT 1 FROM pragma_table_info('webauthn_credentials') WHERE name = 'name'`)
}
