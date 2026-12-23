// SPDX-License-Identifier: BUSL-1.1

package database

import (
	"context"
	"errors"
	"fmt"
)

// carryAuditLog compares entries by what they say, not by ID, since the older
// database may be from another machine. Equal entries are numbered, so that of
// two in the current log and one in the older, one is added. The columns are
// those the table has had since the first schema; TestCarryAuditLogKnowsEveryColumn
// fails when a migration adds one.
const carryAuditLog = `
WITH theirs AS (
	SELECT id, action, user, resource_type, resource_id, old_value_json, new_value_json, ip_address, user_agent,
		timestamp, row_number() OVER (PARTITION BY action, user, resource_type, resource_id, old_value_json,
			new_value_json, ip_address, user_agent, timestamp ORDER BY id) AS nth
	FROM cur.audit_log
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
FROM cur.audit_log WHERE id NOT IN (SELECT id FROM known) ORDER BY id`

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
	conn, err := openFile(fileDSN(path, "mode=rw&_pragma=busy_timeout(5000)&_txlock=immediate"))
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
	result, err := conn.ExecContext(ctx, carryAuditLog)
	if err != nil {
		return fail(err)
	}
	added, err := result.RowsAffected()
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
