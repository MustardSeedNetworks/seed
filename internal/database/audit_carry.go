// SPDX-License-Identifier: BUSL-1.1

package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// carryAuditLog compares entries by what they say, not by ID, since the older
// database may be from another machine. Equal entries are numbered, so that of
// two in the current log and one in the older, one is added. The columns are
// those the table has had since the first schema; TestCarryAuditLogKnowsEveryColumn
// fails when a migration adds one.
//
// shortened holds the entries of the current log whose values are not compared
// and added as they are.
//
// A column that is NULL, as releases 0.306 and 0.307 left some, counts as empty
// and is added as that: an older release cannot read NULL.
const carryAuditLog = `
WITH current AS (
	SELECT log.id, action, COALESCE(user, '') AS user, COALESCE(resource_type, '') AS resource_type,
		COALESCE(resource_id, '') AS resource_id,
		COALESCE(iif(shortened.id IS NULL, log.old_value_json, shortened.old_value_json), '') AS old_value_json,
		COALESCE(iif(shortened.id IS NULL, log.new_value_json, shortened.new_value_json), '') AS new_value_json,
		COALESCE(ip_address, '') AS ip_address, COALESCE(user_agent, '') AS user_agent, timestamp
	FROM cur.audit_log AS log LEFT JOIN temp.shortened ON shortened.id = log.id
), older AS (
	SELECT id, action, COALESCE(user, '') AS user, COALESCE(resource_type, '') AS resource_type,
		COALESCE(resource_id, '') AS resource_id, COALESCE(old_value_json, '') AS old_value_json,
		COALESCE(new_value_json, '') AS new_value_json, COALESCE(ip_address, '') AS ip_address,
		COALESCE(user_agent, '') AS user_agent, timestamp
	FROM main.audit_log
), theirs AS (
	SELECT id, action, user, resource_type, resource_id, old_value_json, new_value_json, ip_address, user_agent,
		timestamp, row_number() OVER (PARTITION BY action, user, resource_type, resource_id, old_value_json,
			new_value_json, ip_address, user_agent, timestamp ORDER BY id) AS nth
	FROM current
), ours AS (
	SELECT id, action, user, resource_type, resource_id, old_value_json, new_value_json, ip_address, user_agent,
		timestamp, row_number() OVER (PARTITION BY action, user, resource_type, resource_id, old_value_json,
			new_value_json, ip_address, user_agent, timestamp ORDER BY id) AS nth
	FROM older
), known AS (
	SELECT theirs.id FROM theirs JOIN ours USING (action, user, resource_type, resource_id, old_value_json,
		new_value_json, ip_address, user_agent, timestamp, nth)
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
	conn, err := held.openToChange(ctx, "&_pragma=secure_delete(1)")
	if err != nil {
		return fail(err)
	}
	defer func() { _ = conn.close() }()
	if _, err = conn.ExecContext(ctx, `ATTACH DATABASE ? AS cur`, source.dsn); err != nil {
		return fail(err)
	}
	if err = errors.Join(source.recheck(), held.recheck()); err != nil {
		return fail(err)
	}
	added, err := carryEntries(ctx, conn.DB)
	if err != nil {
		return fail(err)
	}
	// The addresses that were shortened are still whole in an older log.
	written, err := conn.finishWritten(ctx)
	if err != nil {
		return fail(err)
	}
	if !written {
		logging.GetLogger().
			WarnContext(ctx, "no room to write the database's log back: webhook addresses that were shortened "+
				"can still be read in it until a later start does that", "event", "database.log_not_written_back", "path", path)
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
