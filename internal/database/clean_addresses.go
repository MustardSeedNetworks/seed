package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/version"
)

const (
	// The batches are small, so that no other writer waits long.
	cleanLogsBatch  = 2_000
	cleanAuditBatch = 200

	// cleanPause lets those who waited for the writer go first.
	cleanPause = 20 * time.Millisecond

	removedByUpgrade = "Details removed by an upgrade."

	// actionSettingsUpdated is the one audited action whose values held a
	// webhook's whole address.
	actionSettingsUpdated = "config.settings.updated"

	// actionAddressesShortened records that audit entries were changed.
	actionAddressesShortened = "audit.addresses_shortened"
)

// addressTable is a table in which older releases wrote webhook addresses.
type addressTable struct {
	name string
	// setting holds the table's [addressProgress] as JSON. Migration 00055 makes
	// it.
	setting string
	batch   int64
	// clean cleans the rows whose number is above after and at most newest, and
	// returns how many it changed.
	clean func(ctx context.Context, tx *sql.Tx, after, newest int64) (int64, error)
}

func addressTables() []addressTable {
	return []addressTable{
		{name: "logs", setting: "logs.old_addresses", batch: cleanLogsBatch, clean: cleanLogLines},
		{name: "audit_log", setting: "audit.old_addresses", batch: cleanAuditBatch, clean: cleanAuditEntries},
	}
}

// addressProgress says which rows are still to be looked at: those numbered up
// to Left, and those above Checked up to Noted. The second range is what was
// written since a release that writes no addresses last ran, since an older one
// starts on this database too.
type addressProgress struct {
	Left    int64 `json:"left"`
	Checked int64 `json:"checked"`
	Noted   int64 `json:"noted"`
	// Changed counts the rows changed since the last audit entry about it.
	Changed int64 `json:"changed"`
}

// next returns the range of the next batch, and the progress once it is done.
func (p addressProgress) next(batch int64) (int64, int64, addressProgress) {
	if p.Checked < p.Noted {
		after := p.Checked
		p.Checked = min(after+batch, p.Noted)
		return after, p.Checked, p
	}
	newest := p.Left
	p.Left = max(newest-batch, 0)
	return p.Left, newest, p
}

func (p addressProgress) done() bool { return p.Left <= 0 && p.Checked >= p.Noted }

// holdsWebhookAddress is the SQL for a text with the error of an older release
// that quotes a webhook's address.
func holdsWebhookAddress(text string) string {
	return strings.ReplaceAll(`(text LIKE '%post alert %://%' OR text LIKE '%build request: parse %://%'
		OR text LIKE '%url is unparseable: %')`, "text", text)
}

const logText = `message || coalesce(metadata_json, '') || coalesce(stack, '')`

// logLineWithheld is the SQL for a log line with such an error that
// [DB.CleanStoredAddresses] has yet to look at.
func logLineWithheld() string {
	const progress = `(SELECT value ->> '%s' FROM settings WHERE key = 'logs.old_addresses')`
	left, checked, noted := fmt.Sprintf(
		progress,
		"left",
	), fmt.Sprintf(
		progress,
		"checked",
	), fmt.Sprintf(
		progress,
		"noted",
	)
	return `((id <= ` + left + ` OR id > ` + checked + ` AND id <= ` + noted + `) AND ` + holdsWebhookAddress(
		logText,
	) + `)`
}

// CleanStoredAddresses removes the webhook addresses that older releases wrote to
// the stored delivery errors, log lines and audit entries. It goes on where it
// stopped, and looks at no row twice. Until a row's turn comes, reading it
// withholds the same.
func (db *DB) CleanStoredAddresses(ctx context.Context) error {
	if err := db.waitForLogWriteBack(ctx); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `UPDATE alert_deliveries SET error = ? WHERE channel = 'webhook' AND `+
		holdsWebhookAddress("error"), removedByUpgrade)
	if err != nil {
		err = fmt.Errorf("remove stored addresses from alert_deliveries: %w", err)
	}
	for _, table := range addressTables() {
		err = errors.Join(err, db.cleanAddresses(ctx, table))
	}
	return err
}

// MarkAddressesClean notes that this release wrote every row there is, so that
// the next start need not look at them. Only for use once
// [DB.CleanStoredAddresses] has succeeded.
func (db *DB) MarkAddressesClean(ctx context.Context) error {
	return db.WithTx(ctx, func(tx *sql.Tx) error {
		for _, table := range addressTables() {
			newest, err := newestRow(ctx, tx, table.name)
			if err != nil {
				return err
			}
			if err = storeProgress(ctx, tx, table, addressProgress{Checked: newest, Noted: newest}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (db *DB) cleanAddresses(ctx context.Context, table addressTable) error {
	if err := db.noteNewRows(ctx, table); err != nil {
		return fmt.Errorf("remove stored addresses from %s: %w", table.name, err)
	}
	for {
		done, err := db.cleanAddressesBatch(ctx, table)
		if err != nil || done {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(cleanPause):
		}
	}
}

func (db *DB) noteNewRows(ctx context.Context, table addressTable) error {
	return db.WithTx(ctx, func(tx *sql.Tx) error {
		progress, err := loadProgress(ctx, tx, table)
		if err != nil {
			return err
		}
		newest, err := newestRow(ctx, tx, table.name)
		if err != nil {
			return err
		}
		progress.Noted = newest
		return storeProgress(ctx, tx, table, progress)
	})
}

func (db *DB) cleanAddressesBatch(ctx context.Context, table addressTable) (bool, error) {
	var done bool
	err := db.WithTx(ctx, func(tx *sql.Tx) error {
		progress, err := loadProgress(ctx, tx, table)
		if err != nil {
			return err
		}
		if done = progress.done(); done {
			return nil
		}
		after, newest, progress := progress.next(table.batch)
		changed, err := cleanWithoutTraces(ctx, tx, table, after, newest)
		if err != nil {
			return fmt.Errorf("remove stored addresses from %s, rows %d to %d: %w", table.name, after+1, newest, err)
		}
		progress.Changed += changed
		if done = progress.done(); done {
			if table.name == "audit_log" {
				if err = recordShortened(ctx, tx, progress.Changed); err != nil {
					return err
				}
			}
			progress.Changed = 0
		}
		return storeProgress(ctx, tx, table, progress)
	})
	return done, err
}

func newestRow(ctx context.Context, tx *sql.Tx, table string) (int64, error) {
	var newest int64
	err := tx.QueryRowContext(ctx, `SELECT coalesce(MAX(id), 0) FROM `+table).Scan(&newest)
	return newest, err
}

func loadProgress(ctx context.Context, tx *sql.Tx, table addressTable) (addressProgress, error) {
	var progress addressProgress
	var stored string
	err := tx.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, table.setting).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return progress, nil
	}
	if err != nil {
		return progress, err
	}
	return progress, json.Unmarshal([]byte(stored), &progress)
}

func storeProgress(ctx context.Context, tx *sql.Tx, table addressTable, progress addressProgress) error {
	value, err := json.Marshal(progress)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO settings (key, value, updated_at) VALUES (?, ?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		table.setting, string(value), time.Now().UTC().Format(time.RFC3339))
	return err
}

// cleanWithoutTraces overwrites the pages that the rows' old text leaves unused,
// which the setting [Open] makes does not. A failure leaves the stricter setting,
// which only costs time.
func cleanWithoutTraces(
	ctx context.Context, tx *sql.Tx, table addressTable, after, newest int64,
) (int64, error) {
	if _, err := tx.ExecContext(ctx, "PRAGMA secure_delete = ON"); err != nil {
		return 0, err
	}
	changed, err := table.clean(ctx, tx, after, newest)
	if err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, "PRAGMA secure_delete = FAST")
	return changed, err
}

// cleanLogLines leaves a line that holds an address its time, level and
// component. Its message, other fields and stack go.
func cleanLogLines(ctx context.Context, tx *sql.Tx, after, newest int64) (int64, error) {
	const query = `UPDATE logs SET message = ?1, metadata_json = json_object('error', ?1), stack = NULL
		WHERE id > ?2 AND id <= ?3 AND `
	result, err := tx.ExecContext(ctx, query+holdsWebhookAddress(logText), removedByUpgrade, after, newest)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func cleanAuditEntries(ctx context.Context, tx *sql.Tx, after, newest int64) (int64, error) {
	entries, err := longAuditEntries(ctx, tx, "audit_log", after, newest)
	if err != nil {
		return 0, err
	}
	return int64(len(entries)), shortenAuditEntries(ctx, tx, entries)
}

// recordShortened adds an audit entry that says how many others were changed, if
// any were, and by which release.
func recordShortened(ctx context.Context, tx *sql.Tx, entries int64) error {
	if entries == 0 {
		return nil
	}
	value, err := json.Marshal(struct {
		Entries int64  `json:"entries"`
		Release string `json:"release"`
	}{entries, version.GetVersion()})
	if err != nil {
		return err
	}
	return recordAuditLog(ctx, tx.ExecContext, &AuditLogEntry{
		Action: actionAddressesShortened, ResourceType: "audit_log", ResourceID: "webhook", NewValueJSON: string(value),
	})
}

// auditValues are the values of an audit entry, with the webhook's host in place
// of its address.
type auditValues struct {
	id       int64
	old, new sql.NullString
}

type sqlConn interface {
	rowQuerier
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// longAuditEntries returns the entries of table in the range that hold a
// webhook's whole address, with what they should hold.
func longAuditEntries(ctx context.Context, conn sqlConn, table string, after, newest int64) ([]auditValues, error) {
	rows, err := conn.QueryContext(ctx, `SELECT id, old_value_json, new_value_json FROM `+table+`
		WHERE id > ? AND id <= ? AND action = ?`, after, newest, actionSettingsUpdated)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var long []auditValues
	for rows.Next() {
		var stored auditValues
		if err = rows.Scan(&stored.id, &stored.old, &stored.new); err != nil {
			return nil, err
		}
		short := stored
		short.old.String, short.new.String = shortAuditValue(stored.old.String), shortAuditValue(stored.new.String)
		if short != stored {
			long = append(long, short)
		}
	}
	return long, rows.Err()
}

func shortenAuditEntries(ctx context.Context, conn sqlConn, entries []auditValues) error {
	for _, entry := range entries {
		if _, err := conn.ExecContext(ctx, `UPDATE audit_log SET old_value_json = ?, new_value_json = ? WHERE id = ?`,
			entry.old, entry.new, entry.id); err != nil {
			return err
		}
	}
	return nil
}

// shortAuditValue returns the general settings in an audit entry as new entries
// hold them: with the webhook's host in place of its address. Of a value that is
// no JSON object, nothing is kept if it may hold an address.
func shortAuditValue(value string) string {
	if !json.Valid([]byte(value)) || !strings.HasPrefix(strings.TrimSpace(value), "{") {
		if strings.Contains(value, "://") {
			return `"` + removedByUpgrade + `"`
		}
		return value
	}
	start, end := jsonField(value, "alerts", "webhook", "url")
	var address string
	if start == end || json.Unmarshal([]byte(value[start:end]), &address) != nil {
		return value
	}
	host, err := json.Marshal(config.WebhookHost(address))
	if err != nil || address == config.WebhookHost(address) {
		return value
	}
	return value[:start] + string(host) + value[end:]
}

// jsonField returns where in object, which is valid JSON, the value called name
// is written, or the one inside it at the path below, or an empty range.
func jsonField(object, name string, below ...string) (int, int) {
	decoder := json.NewDecoder(strings.NewReader(object))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return 0, 0
	}
	for decoder.More() {
		found, err := decoder.Token()
		if err != nil {
			return 0, 0
		}
		var value json.RawMessage
		if err = decoder.Decode(&value); err != nil {
			return 0, 0
		}
		if found != name {
			continue
		}
		end := int(decoder.InputOffset())
		start := end - len(value)
		if len(below) > 0 {
			from, to := jsonField(string(value), below[0], below[1:]...)
			start, end = start+from, start+to
		}
		return start, end
	}
	return 0, 0
}
