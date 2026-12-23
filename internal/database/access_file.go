// SPDX-License-Identifier: BUSL-1.1

package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// journalSuffixes name the files SQLite keeps beside a database while it is
// open, and leaves there when its process is killed.
func journalSuffixes() []string { return []string{"-wal", "-journal"} }

// readableDatabase returns a DSN that reads the database at path, which no
// process may have open, without writing anything beside it, and what to do
// when finished. Where SQLite would have to write, because a journal is left
// to replay, it reads a private copy instead, made in workDir: a directory only
// the caller can write, on a disk with room for it.
func readableDatabase(path, workDir string) (string, func(), error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", nil, err
	}
	if err = refuseLinks(path); err != nil {
		return "", nil, err
	}
	unfinished := false
	for _, suffix := range journalSuffixes() {
		info, statErr := os.Stat(path + suffix)
		if statErr != nil && !errors.Is(statErr, fs.ErrNotExist) {
			return "", nil, statErr
		}
		unfinished = unfinished || (statErr == nil && info.Size() > 0)
	}
	if !unfinished {
		return fileDSN(path, "mode=ro&immutable=1"), func() {}, nil
	}

	dir, err := os.MkdirTemp(workDir, workingCopyPrefix)
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	copied := filepath.Join(dir, filepath.Base(path))
	err = copyPrivate(path, copied)
	for _, suffix := range journalSuffixes() {
		if err == nil {
			if err = copyPrivate(path+suffix, copied+suffix); errors.Is(err, fs.ErrNotExist) {
				err = nil
			}
		}
	}
	if err != nil {
		cleanup()
		return "", nil, err
	}
	return fileDSN(copied, "mode=rw"), cleanup, nil
}

const workingCopyPrefix = ".seed-read-"

// RemoveWorkingCopies removes the working copies that a killed run left in
// workDir. They hold everything the database did. Call it while nothing else
// works there.
func RemoveWorkingCopies(workDir string) error {
	left, err := filepath.Glob(filepath.Join(workDir, workingCopyPrefix+"*"))
	if err != nil {
		return err
	}
	var problems []error
	for _, dir := range left {
		problems = append(problems, os.RemoveAll(dir))
	}
	return errors.Join(problems...)
}

// ErrLinkedDatabase refuses a database, or a journal beside it, that is a link
// or no regular file. Root works on files here that the service account could
// have replaced, and must not read or change another file through them.
var ErrLinkedDatabase = errors.New("a link or not a regular file")

// refuseLinks reports a missing database as [fs.ErrNotExist], and one that must
// not be opened as [ErrLinkedDatabase].
func refuseLinks(path string) error {
	for _, suffix := range append([]string{"", "-shm"}, journalSuffixes()...) {
		info, err := os.Lstat(path + suffix)
		if suffix != "" && errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s: %w", path+suffix, ErrLinkedDatabase)
		}
	}
	return nil
}

func copyPrivate(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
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
