package database_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/version"
)

// 00055 and the cleaning after it remove the receiver's address from what a
// failed webhook left behind, and nothing else.
func TestUpgradeRemovesStoredWebhookAddresses(t *testing.T) {
	t.Parallel()
	const (
		removed = "Details removed by an upgrade."
		leaked  = `post alert 7: Post "https://hooks.slack.com/services/T0/B1/SENTINEL": dial tcp: no such host`
		inJSON  = `{"channel":"webhook","error":"post alert 7: Post \"https://hooks.slack.com/services/SENTINEL\": EOF"}`
		refused = "receiver answered 401 for alert 7"
	)
	db := migrateTo(t, 54)
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(t.Context(), query, args...)
		require.NoError(t, err)
	}
	for i, delivery := range [][2]string{{"webhook", leaked}, {"webhook", refused}, {"email", "connect to mail:25: EOF"}} {
		exec(`INSERT INTO alerts (id, type, severity, title, message, created_at)
			VALUES (?, 'health', 'warning', 't', 'm', '2026-12-22T00:00:00Z')`, i+1)
		exec(`INSERT INTO alert_deliveries (alert_id, channel, status, error) VALUES (?, ?, 'failed', ?)`,
			i+1, delivery[0], delivery[1])
	}
	// The first and the last batch each hold lines to clean.
	for _, log := range []struct {
		id                       int
		message, metadata, stack string
	}{
		{1, "alert delivery failed", inJSON, ""},
		{2, "page error: " + leaked, `{"a":1}`, "at " + leaked},
		{3, "started", `{"url":"https://192.0.2.1/x"}`, "at main"},
		{4, "alert delivery failed", strings.Replace(inJSON, "post alert 7: Post", "build request: parse", 1), ""},
		{45_000, "alert delivery failed", inJSON, ""},
	} {
		exec(`INSERT INTO logs (id, timestamp, level, layer, duration_ms, message, metadata_json, stack)
			VALUES (?, '2026-12-22T00:00:00Z', 'ERROR', 'backend', 0, ?, ?, ?)`,
			log.id, log.message, log.metadata, log.stack)
	}
	path := queryStrings(t, db, `SELECT file FROM pragma_database_list WHERE name = 'main'`)[0]
	require.NoError(t, db.Close())

	seed, err := database.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = seed.Close() })
	shown, err := seed.Logs().List(t.Context(), database.LogListOptions{})
	require.NoError(t, err)
	require.Len(t, shown, 5)
	for _, entry := range shown {
		require.NotContains(t, entry.Message+entry.Metadata+entry.Stack, "SENTINEL", "shown before it is cleaned")
	}
	shown, err = seed.Logs().List(t.Context(), database.LogListOptions{Search: "SENTINEL"})
	require.NoError(t, err)
	require.Empty(t, shown, "a search finds what is withheld")
	for range 2 {
		require.NoError(t, seed.CleanStoredAddresses(t.Context()))
	}

	raw, err := sql.Open("sqlite", "file:"+path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = raw.Close() })
	require.Equal(t, []string{removed, refused, "connect to mail:25: EOF"},
		queryStrings(t, raw, `SELECT error FROM alert_deliveries ORDER BY alert_id`))
	require.Equal(t, []string{removed, removed, "started", removed, removed},
		queryStrings(t, raw, `SELECT message FROM logs ORDER BY id`))
	cleaned := `{"error":"` + removed + `"}`
	require.Equal(t, []string{cleaned, cleaned, `{"url":"https://192.0.2.1/x"}`, cleaned, cleaned},
		queryStrings(t, raw, `SELECT metadata_json FROM logs ORDER BY id`))
	require.Equal(t, []string{"", "", "at main", "", ""},
		queryStrings(t, raw, `SELECT coalesce(stack, '') FROM logs ORDER BY id`))
	require.Equal(t, []string{"0"}, queryStrings(t, raw,
		`SELECT value ->> 'left' FROM settings WHERE key = 'logs.old_addresses'`))
}

// A stored audit entry gets the address that a new one would have.
func TestUpgradeShortensAuditedAddresses(t *testing.T) {
	t.Parallel()
	addresses := []string{
		"https://hooks.example.com/services/SENTINEL",
		"https://user:SENTINEL@hooks.example.com/T/B/x",
		"https://SENTINEL@hooks.example.com:8443",
		"https://hooks.example.com:8443/a?b=/SENTINEL",
		"http://[2001:db8::1]:8443/SENTINEL",
		"https://hooks.example.com",
		"https://hooks.example.com?SENTINEL/x",
		"https://hooks.example.com#SENTINEL/x@y",
		"HTTPS://Hooks.example.com/SENTINEL",
		"https://h:SENTINEL/x",
		"SENTINEL",
		"https://h/a@SENTINEL",
		"https://hooks.example.com/run?a=1&sig=<SENTINEL>",
		"",
	}
	db := migrateTo(t, 54)
	rawExec(t, db, "PRAGMA secure_delete = FAST") // as Open sets it
	add := func(value any) {
		t.Helper()
		_, err := db.ExecContext(t.Context(), `INSERT INTO audit_log (action, user, resource_type,
			resource_id, ip_address, user_agent, old_value_json, new_value_json, timestamp)
			VALUES ('config.settings.updated', '', '', '', '', '', ?, ?, '2026-12-22T00:00:00Z')`, value, value)
		require.NoError(t, err)
	}
	var want []string
	for _, address := range addresses {
		// A value this long has pages of its own, which must not keep the old text.
		value, err := json.Marshal(map[string]any{
			"alerts": map[string]any{"webhook": map[string]any{"url": address}},
			"pad":    strings.Repeat("x", 6000),
		})
		require.NoError(t, err)
		add(string(value))
		want = append(want, config.WebhookHost(address))
	}
	others := []string{
		`{"broken`,
		"",
		"[]",
		`{"alerts":{}}`,
		"7",
		`{"alerts":{"webhook":{"url":7}}}`,
		`{"alerts":null}`,
	}
	unreadable := []string{`{"url":"https://h/SENTINEL`, `["https://h/SENTINEL"]`, `"https://h/SENTINEL"`}
	for _, value := range append(others, unreadable...) {
		add(value)
	}
	for range unreadable {
		others = append(others, `"Details removed by an upgrade."`)
	}
	path := queryStrings(t, db, `SELECT file FROM pragma_database_list WHERE name = 'main'`)[0]
	require.NoError(t, db.Close())
	seed, err := database.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = seed.Close() })
	shown, err := seed.GetAuditLogs(t.Context(), database.AuditLogOptions{})
	require.NoError(t, err)
	require.Len(t, shown, len(addresses)+len(others))
	for _, entry := range shown {
		require.NotContains(t, entry.OldValueJSON+entry.NewValueJSON, "SENTINEL", "shown before it is cleaned")
	}
	// Values that are absent.
	_, err = seed.Exec(t.Context(), `INSERT INTO audit_log (action, timestamp) VALUES ('config.settings.updated', 't')`)
	require.NoError(t, err)
	require.NoError(t, seed.CleanStoredAddresses(t.Context()))
	require.NoError(t, seed.Close())
	file, err := os.ReadFile(path)
	require.NoError(t, err)
	require.NotContains(t, string(file), "SENTINEL", "an unused page keeps an address")
	db, err = sql.Open("sqlite", "file:"+path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	for _, column := range []string{"old_value_json", "new_value_json"} {
		require.Equal(t, want, queryStrings(t, db, `SELECT `+column+` ->> '$.alerts.webhook.url' FROM audit_log
			WHERE id <= `+strconv.Itoa(len(addresses))+` ORDER BY id`))
		require.Equal(t, append(others, "NULL"), queryStrings(t, db, `SELECT coalesce(`+column+`, 'NULL') FROM audit_log
			WHERE action = 'config.settings.updated' AND id > `+strconv.Itoa(len(addresses))+` ORDER BY id`))
	}
	changed := len(unreadable)
	for i, address := range addresses {
		if want[i] != address {
			changed++
		}
	}
	require.Equal(t, []string{fmt.Sprintf(`{"entries":%d,"release":%q}`, changed, version.GetVersion())},
		queryStrings(t, db, `SELECT new_value_json FROM audit_log WHERE action = 'audit.addresses_shortened'`))
}

// The cleaning is stopped, the update undone and made again, and lines are
// deleted while it runs.
func TestLoggedAddressesAreCleanedAcrossRestarts(t *testing.T) {
	t.Parallel()
	const left = `SELECT value FROM settings WHERE key = 'logs.old_addresses' AND value ->> 'left' > 0`
	db := migrateTo(t, 54)
	path := queryStrings(t, db, `SELECT file FROM pragma_database_list WHERE name = 'main'`)[0]
	fill := func(db *sql.DB, first, last int) {
		t.Helper()
		_, err := db.ExecContext(
			t.Context(),
			`WITH RECURSIVE n(i) AS (SELECT ? UNION ALL SELECT i + 1000 FROM n WHERE i < ?)
			INSERT INTO logs (id, timestamp, level, layer, message)
			SELECT i, '2026-12-22T00:00:00Z', 'ERROR', 'backend', 'post alert 7: Post "https://h/SENTINEL": EOF' FROM n`,
			first,
			last,
		)
		require.NoError(t, err)
	}
	dirty := func(db *database.DB) int {
		t.Helper()
		var n int
		require.NoError(
			t,
			db.QueryRow(t.Context(), `SELECT COUNT(*) FROM logs WHERE message LIKE '%SENTINEL%'`).Scan(&n),
		)
		return n
	}
	fill(db, 1000, 100_000)
	require.NoError(t, db.Close())

	seed, err := database.Open(path)
	require.NoError(t, err)
	ctx, stop := context.WithCancel(t.Context())
	stopped := make(chan error, 1)
	go func() { stopped <- seed.CleanStoredAddresses(ctx) }()
	require.Eventually(t, func() bool { return dirty(seed) < 100 }, 10*time.Second, time.Millisecond)
	stop()
	require.ErrorIs(t, <-stopped, context.Canceled)
	require.Positive(t, dirty(seed), "it was not stopped in the middle")
	require.NoError(t, seed.Close())

	raw, err := sql.Open("sqlite", "file:"+path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = raw.Close() })
	require.Len(t, queryStrings(t, raw, left), 1)
	require.NoError(t, runGoose(t, raw, func(p *goose.Provider) error {
		_, downErr := p.DownTo(t.Context(), 54)
		return downErr
	}))
	require.Empty(t, queryStrings(t, raw, left))
	fill(raw, 101_000, 120_000)
	require.NoError(t, raw.Close())

	seed, err = database.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = seed.Close() })
	go func() { stopped <- seed.CleanStoredAddresses(t.Context()) }()
	_, err = seed.Exec(t.Context(), `DELETE FROM logs WHERE id < 50000 OR id > 115000`)
	require.NoError(t, err)
	require.NoError(t, <-stopped)
	require.Zero(t, dirty(seed))
	var kept, unfinished int
	require.NoError(t, seed.QueryRow(t.Context(), `SELECT COUNT(*) FROM logs`).Scan(&kept))
	require.NoError(t, seed.QueryRow(t.Context(), `SELECT COUNT(*) FROM (`+left+`)`).Scan(&unfinished))
	require.Equal(t, 66, kept)
	require.Zero(t, unfinished)
}

// An older release starts on this database too, after an undone update, and
// writes addresses again. What this release writes stays as it is.
func TestAddressesFromAnOlderReleaseAreCleanedAgain(t *testing.T) {
	t.Parallel()
	const (
		line  = `post alert 7: Post "https://hooks.example/SENTINEL": EOF`
		value = `{"alerts":{"webhook":{"url":"https://h.example/SENTINEL"}},"note":"https://h.example/SENTINEL"}`
		short = `{"alerts":{"webhook":{"url":"https://h.example"}},"note":"https://h.example/SENTINEL"}`
	)
	seed, err := database.Open(filepath.Join(t.TempDir(), "seed.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = seed.Close() })
	write := func() {
		t.Helper()
		require.NoError(
			t,
			seed.Logs().Create(t.Context(), &database.LogEntry{Level: "ERROR", Layer: "backend", Message: line}),
		)
		_, execErr := seed.Exec(t.Context(), `INSERT INTO audit_log (action, new_value_json, timestamp)
			VALUES ('config.settings.updated', ?, 't')`, value)
		require.NoError(t, execErr)
	}
	column := func(query string) []string {
		t.Helper()
		var values []string
		rows, queryErr := seed.Query(t.Context(), query)
		require.NoError(t, queryErr)
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var v string
			require.NoError(t, rows.Scan(&v))
			values = append(values, v)
		}
		require.NoError(t, rows.Err())
		return values
	}
	require.NoError(t, seed.CleanStoredAddresses(t.Context()))
	require.NoError(t, seed.MarkAddressesClean(t.Context()))

	write()
	shown, err := seed.Logs().List(t.Context(), database.LogListOptions{Search: "SENTINEL"})
	require.NoError(t, err)
	require.Len(t, shown, 1, "a line this release wrote is withheld")
	require.Equal(t, line, shown[0].Message)

	require.NoError(t, seed.CleanStoredAddresses(t.Context()))
	require.Equal(t, []string{"Details removed by an upgrade."}, column(`SELECT message FROM logs`))
	const settings = `SELECT new_value_json FROM audit_log WHERE action = 'config.settings.updated' ORDER BY id`
	require.Equal(t, []string{short}, column(settings), "only the webhook's own field changes")

	require.NoError(t, seed.MarkAddressesClean(t.Context()))
	write()
	require.NoError(t, seed.MarkAddressesClean(t.Context()))
	require.NoError(t, seed.CleanStoredAddresses(t.Context()))
	require.Equal(t, []string{"Details removed by an upgrade.", line}, column(`SELECT message FROM logs ORDER BY id`),
		"rows marked as this release's were changed")
	require.Equal(t, []string{short, value}, column(settings))
	require.Len(t, column(`SELECT id FROM audit_log WHERE action = 'audit.addresses_shortened'`), 1)
}

// No row is missed where two batches meet.
func TestAddressCleaningCrossesBatches(t *testing.T) {
	t.Parallel()
	db := migrateTo(t, 54)
	path := queryStrings(t, db, `SELECT file FROM pragma_database_list WHERE name = 'main'`)[0]
	const numbers = `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < %d) `
	rawExec(t, db, fmt.Sprintf(numbers, 4001)+`INSERT INTO logs (timestamp, level, layer, message)
		SELECT 't', 'ERROR', 'backend', 'post alert 7: Post "https://h/SENTINEL": EOF' FROM n`)
	rawExec(t, db, fmt.Sprintf(numbers, 401)+`INSERT INTO audit_log (action, new_value_json, timestamp)
		SELECT 'config.settings.updated', '{"alerts":{"webhook":{"url":"https://h/SENTINEL"}}}', 't' FROM n`)
	require.NoError(t, db.Close())
	seed, err := database.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = seed.Close() })
	require.NoError(t, seed.CleanStoredAddresses(t.Context()))
	var lines, entries, recorded int
	require.NoError(t, seed.QueryRow(t.Context(), `SELECT (SELECT COUNT(*) FROM logs WHERE message LIKE '%SENTINEL%'),
		(SELECT COUNT(*) FROM audit_log WHERE new_value_json LIKE '%SENTINEL%'),
		(SELECT new_value_json ->> 'entries' FROM audit_log WHERE action = 'audit.addresses_shortened')`).
		Scan(&lines, &entries, &recorded))
	require.Zero(t, lines)
	require.Zero(t, entries)
	require.Equal(t, 401, recorded)
}

func TestAddressCleaningNamesTheRowsItFailedOn(t *testing.T) {
	t.Parallel()
	db := migrateTo(t, 55)
	path := queryStrings(t, db, `SELECT file FROM pragma_database_list WHERE name = 'main'`)[0]
	rawExec(t, db, `INSERT INTO logs (timestamp, level, layer, message)
		VALUES ('t', 'ERROR', 'backend', 'post alert 7: Post "https://h/SENTINEL": EOF')`)
	rawExec(t, db, `CREATE TRIGGER refuse BEFORE UPDATE ON logs BEGIN SELECT RAISE(ABORT, 'refused'); END`)
	require.NoError(t, db.Close())
	seed, err := database.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = seed.Close() })
	require.ErrorContains(t, seed.CleanStoredAddresses(t.Context()), "from logs, rows 1 to 1: ")
}

// Only the cleaning overwrites pages: other writes keep the setting that Open
// makes, whether the cleaning succeeds or fails.
func TestAddressCleaningLeavesTheSettingOfOtherWrites(t *testing.T) {
	t.Parallel()
	const fast = 2
	seed, err := database.Open(filepath.Join(t.TempDir(), "seed.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = seed.Close() })
	setting := func() int {
		t.Helper()
		var value int
		require.NoError(t, seed.WithTx(t.Context(), func(tx *sql.Tx) error {
			return tx.QueryRowContext(t.Context(), "PRAGMA secure_delete").Scan(&value)
		}))
		return value
	}
	require.Equal(t, fast, setting())
	const line = `INSERT INTO logs (timestamp, level, layer, message)
		VALUES ('t', 'ERROR', 'backend', 'post alert 7: Post "https://h/SENTINEL": EOF')`
	_, err = seed.Exec(t.Context(), line)
	require.NoError(t, err)
	require.NoError(t, seed.CleanStoredAddresses(t.Context()))
	require.Equal(t, fast, setting())

	_, err = seed.Exec(t.Context(), line)
	require.NoError(t, err)
	_, err = seed.Exec(
		t.Context(),
		`CREATE TRIGGER refuse BEFORE UPDATE ON logs BEGIN SELECT RAISE(ABORT, 'refused'); END`,
	)
	require.NoError(t, err)
	require.Error(t, seed.CleanStoredAddresses(t.Context()))
	require.Equal(t, fast, setting())
}

// An older release that runs after the first clean-up stores its errors as before.
func TestAlertErrorsFromAnOlderReleaseAreCleanedAgain(t *testing.T) {
	t.Parallel()
	db := migrateTo(t, 54)
	path := queryStrings(t, db, `SELECT file FROM pragma_database_list WHERE name = 'main'`)[0]
	require.NoError(t, db.Close())
	start := func() []string {
		t.Helper()
		seed, err := database.Open(path)
		require.NoError(t, err)
		require.NoError(t, seed.CleanStoredAddresses(t.Context()))
		require.NoError(t, seed.MarkAddressesClean(t.Context()))
		require.NoError(t, seed.Close())
		raw, err := sql.Open("sqlite", path)
		require.NoError(t, err)
		defer func() { _ = raw.Close() }()
		return queryStrings(t, raw, `SELECT error FROM alert_deliveries ORDER BY alert_id`)
	}
	require.Empty(t, start())

	raw, err := sql.Open("sqlite", path)
	require.NoError(t, err)
	for i, text := range []string{
		`post alert 7: Post "https://h/SENTINEL": EOF`, "could not send alert 8 to https://h: EOF",
	} {
		_, err = raw.Exec(`INSERT INTO alerts (id, type, severity, title, message, created_at)
			VALUES (?, 'health', 'warning', 't', 'm', 't')`, i+7)
		require.NoError(t, err)
		_, err = raw.Exec(`INSERT INTO alert_deliveries (alert_id, channel, status, error)
			VALUES (?, 'webhook', 'failed', ?)`, i+7, text)
		require.NoError(t, err)
	}
	require.NoError(t, raw.Close())
	require.Equal(t, []string{"Details removed by an upgrade.", "could not send alert 8 to https://h: EOF"}, start())
}
