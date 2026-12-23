// SPDX-License-Identifier: BUSL-1.1

package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// carryAuditLog compares entries by what they say, not by ID, since the older
// database may be from another machine. Equal entries are numbered, so that of
// two in the current log and one in the older, one is added. The columns are
// those the table has had since the first schema; TestCarryAuditLogKnowsEveryColumn
// fails when a migration adds one.
//
// shortened holds the entries of the current log whose values are not compared
// and added as they are.
const carryAuditLog = `
WITH current AS (
	SELECT log.id, action, user, resource_type, resource_id, ip_address, user_agent, timestamp,
		iif(shortened.id IS NULL, log.old_value_json, shortened.old_value_json) AS old_value_json,
		iif(shortened.id IS NULL, log.new_value_json, shortened.new_value_json) AS new_value_json
	FROM cur.audit_log AS log LEFT JOIN temp.shortened ON shortened.id = log.id
), theirs AS (
	SELECT id, action, user, resource_type, resource_id, old_value_json, new_value_json, ip_address, user_agent,
		timestamp, row_number() OVER (PARTITION BY action, user, resource_type, resource_id, old_value_json,
			new_value_json, ip_address, user_agent, timestamp ORDER BY id) AS nth
	FROM current
), ours AS (
	SELECT action, user, resource_type, resource_id, old_value_json, new_value_json, ip_address, user_agent,
		timestamp, row_number() OVER (PARTITION BY action, user, resource_type, resource_id, old_value_json,
			new_value_json, ip_address, user_agent, timestamp ORDER BY id) AS nth
	FROM main.audit_log
), known AS (
	SELECT theirs.id FROM theirs JOIN ours ON ours.timestamp = theirs.timestamp AND ours.action = theirs.action
		AND ours.nth = theirs.nth AND ours.user IS theirs.user
		AND ours.resource_type IS theirs.resource_type AND ours.resource_id IS theirs.resource_id
		AND ours.old_value_json IS theirs.old_value_json AND ours.new_value_json IS theirs.new_value_json
		AND ours.ip_address IS theirs.ip_address AND ours.user_agent IS theirs.user_agent
)
INSERT INTO main.audit_log (action, user, resource_type, resource_id, old_value_json, new_value_json, ip_address,
	user_agent, timestamp)
SELECT action, user, resource_type, resource_id, old_value_json, new_value_json, ip_address, user_agent, timestamp
FROM current WHERE id NOT IN (SELECT id FROM known) ORDER BY id`

// shortenBothLogs takes webhook addresses out of the older log, and notes in
// temp.shortened what the current one, which is only read, would hold without
// them. A release before schema 55 wrote them, so one entry can have its address
// in one log and not in the other.
func shortenBothLogs(ctx context.Context, conn *sql.Tx) error {
	if _, err := conn.ExecContext(ctx, `CREATE TEMP TABLE shortened
		(id INTEGER PRIMARY KEY, old_value_json TEXT, new_value_json TEXT)`); err != nil {
		return err
	}
	var shortened int64
	if err := eachLongEntry(ctx, conn, "main.audit_log", func(entries []auditValues) error {
		shortened += int64(len(entries))
		return shortenAuditEntries(ctx, conn, entries)
	}); err != nil {
		return err
	}
	if err := recordShortened(ctx, conn, shortened); err != nil {
		return err
	}
	return eachLongEntry(ctx, conn, "cur.audit_log", func(entries []auditValues) error {
		for _, entry := range entries {
			if _, err := conn.ExecContext(ctx, `INSERT INTO temp.shortened (id, old_value_json, new_value_json)
				VALUES (?, ?, ?)`, entry.id, entry.old, entry.new); err != nil {
				return err
			}
		}
		return nil
	})
}

func eachLongEntry(ctx context.Context, conn sqlConn, table string, handle func([]auditValues) error) error {
	var newest int64
	if err := conn.QueryRowContext(ctx, `SELECT coalesce(MAX(id), 0) FROM `+table).Scan(&newest); err != nil {
		return err
	}
	for after := int64(0); after < newest; after += cleanAuditBatch {
		entries, err := longAuditEntries(ctx, conn, table, after, after+cleanAuditBatch)
		if err != nil {
			return err
		}
		if err = handle(entries); err != nil {
			return err
		}
	}
	return nil
}

// CarryAuditLog adds the audit entries that the database at current has and
// the older one at path lacks, in their order, and returns how many. Neither
// may be open in another process; current is only read. Repeating a call adds
// nothing. workDir is as for [ReadAccessState].
func CarryAuditLog(ctx context.Context, path, current, workDir string) (int64, error) {
	fail := func(err error) (int64, error) {
		return 0, fmt.Errorf("carry the audit log over to %s: %w", path, err)
	}
	source, err := readableDatabase(current, workDir)
	if err != nil {
		return fail(err)
	}
	defer source.close()
	held, err := holdDatabase(path)
	if err != nil {
		return fail(err)
	}
	defer held.close()
	// secure_delete: an address that is shortened must not stay in an unused page.
	conn, err := openFile(
		fileDSN(path, "mode=rw&_pragma=busy_timeout(5000)&_pragma=secure_delete(1)&_txlock=immediate"),
	)
	if err != nil {
		return fail(err)
	}
	defer func() { _ = conn.Close() }()
	if _, err = conn.ExecContext(ctx, `ATTACH DATABASE ? AS cur`, source.dsn); err != nil {
		return fail(err)
	}
	if err = errors.Join(source.recheck(), held.recheck()); err != nil {
		return fail(err)
	}
	added, err := carryEntries(ctx, conn)
	if err != nil {
		return fail(err)
	}
	// The change must be in the main file, since a caller may move that alone.
	if _, err = conn.ExecContext(ctx, "PRAGMA main.wal_checkpoint(TRUNCATE)"); err != nil {
		return fail(fmt.Errorf("checkpoint: %w", err))
	}
	if err = conn.Close(); err != nil {
		return fail(err)
	}
	return added, nil
}

func carryEntries(ctx context.Context, conn *sql.DB) (int64, error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	if err = shortenBothLogs(ctx, tx); err != nil {
		return 0, err
	}
	result, err := tx.ExecContext(ctx, carryAuditLog)
	if err != nil {
		return 0, err
	}
	added, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	return added, tx.Commit()
}
