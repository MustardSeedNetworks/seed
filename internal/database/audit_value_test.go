package database_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/version"
)

func TestAuditLogKeepsNoSecretPartOfAValue(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, value, want string }{
		{"webhook", `{"alerts":{"webhook":{"url":"https://h.example/S?k=S"}}}`, `{"alerts":{"webhook":{"url":"https://h.example"}}}`},
		{"mail user", `{"alerts": {"email": {"username": "S", "from": "a@example.com"}}}`, `{"alerts": {"email": {"username": "set", "from": "a@example.com"}}}`},
		{"no mail user", `{"alerts":{"email":{"username":""}}}`, `{"alerts":{"email":{"username":""}}}`},
		{"mirror", `{"mode":"off","source":"https://u:S@m.example/S/seed"}`, `{"mode":"off","source":"https://m.example"}`},
		{"GitHub", `{"source":"github"}`, `{"source":"github"}`},
		{"directory", `{"source":"/srv/seed"}`, `{"source":"/srv/seed"}`},
		{"user part", `{"a":[{"b":"https://u:S@h.example:8443/v2.0?t=S#S"}]}`, `{"a":[{"b":"https://h.example:8443/v2.0"}]}`},
		{"port that is no number", `{"a":"https://u:S@h.example:S/a"}`, `{"a":"https://"}`},
		{"host", `{"dns":["u:S@ns.example","ns2.example"]}`, `{"dns":["[REDACTED]@ns.example","ns2.example"]}`},
		{"password with an @", `{"a":"u:S@S@ns.example"}`, `{"a":"[REDACTED]@ns.example"}`},
		{"password with an @ and a slash", `{"a":"https://u:S@S/S@h.example/a"}`, `{"a":"https://"}`},
		{"password with a space", `{"a":"u:S S@ns.example"}`, `{"a":"[REDACTED]@ns.example"}`},
		{"address in a sentence", `{"a":"Get \"https://h.example/p?token=S\": EOF"}`, `{"a":"Get \"https://h.example/p\": EOF"}`},
		{"sentence", `{"a":"Contact: ops@example.com"}`, `{"a":"Contact: ops@example.com"}`},
		{"path stays", `{"issuer":"https://login.example/tenant/v2.0"}`, `{"issuer":"https://login.example/tenant/v2.0"}`},
		{"spacing and numbers stay", `{ "n" : 1.50, "x":null, "u":"\u00fc", "e":{}, "l":[ ] }`, `{ "n" : 1.50, "x":null, "u":"\u00fc", "e":{}, "l":[ ] }`},
		{"escapes", `{"a":"\/","b":"u:S@h","c":"\u0041"}`, `{"a":"\/","b":"[REDACTED]@h","c":"\u0041"}`},
		{"credentials", `{"clientSecret":"S","hasSecret":true,"tokenUrl":"/t","a":{"credentials":{"username":"S"}},"password":""}`, `{"clientSecret":"set","hasSecret":true,"tokenUrl":"/t","a":{"credentials":"set"},"password":""}`},
		{"credentials of other kinds", `{"password" : 1234, "tokens":["S"], "secret":{"v":"S"}, "x_api-key":0}`, `{"password" : "set", "tokens":"set", "secret":"set", "x_api-key":"set"}`},
		{"credentials that say nothing", `{"password":null,"tokens":[ ],"secret":{},"clearSecret":true,"psk":false}`, `{"password":null,"tokens":[ ],"secret":{},"clearSecret":true,"psk":false}`},
		{"other names", `{"pass":"p","key":"a","keyName":"b","monkey":"c","communityName":"d"}`, `{"pass":"p","key":"a","keyName":"b","monkey":"c","communityName":"d"}`},
		{"names of fields", `{ "https://u:S@h.example/a?t=S" : 1, "u:S@h.example":{"b":2}}`, `{ "https://h.example/a" : 1, "[REDACTED]@h.example":{"b":2}}`},
		{"webhook elsewhere", `{"config":{"webhook":{"url":"https://h.example/S"}},"webhook_url":"https://h.example/S"}`, `{"config":{"webhook":{"url":"https://h.example"}},"webhook_url":"https://h.example"}`},
		{"webhook of a service", `{"slackWebhook":"https://hooks.slack.example/services/S"}`, `{"slackWebhook":"https://hooks.slack.example"}`},
		{"webhook of another", `{"teamsWebhook":{"address":"https://t.example/S"}}`, `{"teamsWebhook":{"address":"https://t.example"}}`},
		{"list of webhooks", `{"webhookUrls":["https://a.example/S","https://b.example/S"]}`, `{"webhookUrls":["https://a.example","https://b.example"]}`},
		{"webhook as a name", `{"webhooks":{"https://a.example/S":true}}`, `{"webhooks":{"https://a.example":true}}`},
		{"webhook without a scheme", `{"webhook":"a.example/S"}`, `{"webhook":""}`},
		{"no address of a webhook", `{"webhook":{"label":"Ops channel"}}`, `{"webhook":{"label":"Ops channel"}}`},
		{"no scheme", `{"a":["h.example/hook?t=S","h.example#S","h:80?S","//u:S@h.example/a","at h.example/a?t=S now"]}`, `{"a":["h.example/hook","h.example","h:80","[REDACTED]@h.example/a","at h.example/a now"]}`},
		{"user in a sentence", `{"a":"ask admin:S@ns.example or admin:S S@ns.example first"}`, `{"a":"ask [REDACTED]@ns.example first"}`},
		// It looks like a password with spaces, and is hidden rather than let one through.
		{"time before a mail address", `{"a":"22:00 contact ops@example.com"}`, `{"a":"[REDACTED]@example.com"}`},
		{"user before an address", `{"a":"u:S@ns.example https://h.example/a?t=S"}`, `{"a":"[REDACTED]@ns.example https://h.example/a"}`},
		{"encoded address", `{"a":"https://h.example/login/https%3A%2F%2Fu%3AS%40h"}`, `{"a":"https://h.example/login/https[REDACTED]"}`},
		{"names with a mark", `{"a":"Rack#3","b":"Ready? Yes. v1.0? No"}`, `{"a":"Rack#3","b":"Ready? Yes. v1.0? No"}`},
		{"not an object", `["https://h.example/S"]`, `"Details removed by an upgrade."`},
		{"not JSON", `{"a":"https://u:S@h`, `"Details removed by an upgrade."`},
		{"not JSON, no address", `{"a`, `{"a`},
		{"empty", ``, ``},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			db, err := database.Open(dbtest.Path(t))
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			entry := &database.AuditLogEntry{Action: "x", OldValueJSON: tc.value, NewValueJSON: tc.value}
			require.NoError(t, db.RecordAuditLog(t.Context(), entry))
			var before, after string
			require.NoError(t, db.QueryRow(t.Context(), `SELECT old_value_json, new_value_json FROM audit_log`).
				Scan(&before, &after))
			require.Equal(t, tc.want, before)
			require.Equal(t, tc.want, after)
		})
	}
}

func TestAuditLogKnowsACredentialByItsName(t *testing.T) {
	t.Parallel()
	db, err := database.Open(dbtest.Path(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	names := []string{
		"password",
		"passphrases",
		"clientSecret",
		"bearer_token",
		"tokens",
		"credential",
		"credentials",
		"snmpCommunity",
		"communities",
		"psk",
		"wifiPSK",
		"apiKey",
		"API-Keys",
		"authKey",
		"privKey",
		"privateKey",
		"routing_key",
		"secretKey",
		"preSharedKey",
		"pwd",
		"db_passwd",
		"accessKey",
		"clientKey",
		"signingKey",
		"encryptionKey",
		"sessionKey",
		"masterKey",
		"cookies",
		"jwt",
		"bearer",
		"Authorization",
		"dsn",
		"connectionString",
	}
	value := map[string]string{}
	for _, name := range names {
		value[name] = "SENTINEL"
	}
	encoded, err := json.Marshal(value)
	require.NoError(t, err)
	require.NoError(t, db.RecordAuditLog(t.Context(), &database.AuditLogEntry{NewValueJSON: string(encoded)}))
	var stored string
	require.NoError(t, db.QueryRow(t.Context(), `SELECT new_value_json FROM audit_log`).Scan(&stored))
	require.NotContains(t, stored, "SENTINEL")
}

// The number of revoked API tokens is shown, although the field is named after
// them. A token is hidden in every field, that one included.
func TestAuditLogShowsHowManyTokensWereRevoked(t *testing.T) {
	t.Parallel()
	const hidden = `[REDACTED]`
	for _, tc := range []struct{ name, value, want string }{
		{"count", `{"apiTokensRevoked":3,"accountsDeactivated":["bob"]}`, `{"accountsDeactivated":["bob"],"apiTokensRevoked":3}`},
		{"count further down", `{"a":[{"apiTokensRevoked":12}]}`, `{"a":[{"apiTokensRevoked":12}]}`},
		{"token in the count's field", `{"apiTokensRevoked":"SENTINEL"}`, `{"apiTokensRevoked":"` + hidden + `"}`},
		{"tokens in the count's field", `{"apiTokensRevoked":["SENTINEL"]}`, `{"apiTokensRevoked":["` + hidden + `"]}`},
		{"token beside a count", `{"a":{"apiTokensRevoked":3},"b":{"apiTokensRevoked":"SENTINEL"}}`, `{"a":{"apiTokensRevoked":"` + hidden + `"},"b":{"apiTokensRevoked":"` + hidden + `"}}`},
		{"other fields", `{"apiTokensRevoked":3,"apiTokenValue":"SENTINEL","tokenNumber":4711}`, `{"apiTokenValue":"` + hidden + `","apiTokensRevoked":3,"tokenNumber":"` + hidden + `"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			db, err := database.Open(dbtest.Path(t))
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			entry := &database.AuditLogEntry{Action: "x", NewValueJSON: tc.value}
			require.NoError(t, db.RecordAuditLog(t.Context(), entry))
			entries, err := db.GetAuditLogs(t.Context(), database.AuditLogOptions{})
			require.NoError(t, err)
			require.Len(t, entries, 1)
			require.Equal(t, tc.want, entries[0].NewValueJSON)
		})
	}
}

// What a restore records reaches the reader with its number.
func TestAuditLogShowsTheCountOfARestore(t *testing.T) {
	t.Parallel()
	db, err := database.Open(dbtest.Path(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	for _, changes := range []any{database.AccessChanges{TokensRevoked: 2}, database.ForwardChanges{TokensRevoked: 2}} {
		encoded, marshalErr := json.Marshal(changes)
		require.NoError(t, marshalErr)
		entry := &database.AuditLogEntry{Action: "x", NewValueJSON: string(encoded)}
		require.NoError(t, db.RecordAuditLog(t.Context(), entry))
	}
	entries, err := db.GetAuditLogs(t.Context(), database.AuditLogOptions{})
	require.NoError(t, err)
	require.Len(t, entries, 2)
	for _, entry := range entries {
		require.Contains(t, entry.NewValueJSON, `"apiTokensRevoked":2`)
	}
}

// Entries of older releases are cleaned once more, also where that was done
// before the audit log kept this little.
func TestUpgradeCleansTheAuditLogAgain(t *testing.T) {
	t.Parallel()
	db := migrateTo(t, 55)
	path := queryStrings(t, db, `SELECT file FROM pragma_database_list WHERE name = 'main'`)[0]
	rawExec(t, db, `INSERT INTO audit_log (action, old_value_json, timestamp) VALUES
		('update.settings_changed', '{"source":"https://u:S@m.example/S"}', 't'), ('x', '{"a":1}', 't')`)
	rawExec(t, db, `INSERT INTO settings (key, value, updated_at)
		VALUES ('audit.old_addresses', '{"left":0,"checked":2,"noted":2,"changed":0}', 't')`)
	require.NoError(t, db.Close())
	seed, err := database.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = seed.Close() })
	require.NoError(t, seed.CleanStoredAddresses(t.Context()))
	require.NoError(t, seed.Close())
	db, err = sql.Open("sqlite", path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	require.Equal(
		t,
		[]string{`{"source":"https://m.example"}`, `{"a":1}`},
		queryStrings(
			t,
			db,
			`SELECT old_value_json FROM audit_log WHERE action <> 'audit.addresses_shortened' ORDER BY id`,
		),
	)
	require.Equal(t, []string{"1"}, queryStrings(t, db,
		`SELECT new_value_json ->> 'entries' FROM audit_log WHERE action = 'audit.addresses_shortened'`))
}

// The first cleaning worked from the newest entry down and stopped halfway.
func TestUpgradeWithTheFirstCleaningUnfinished(t *testing.T) {
	t.Parallel()
	const entries, left = 401, 201
	db := migrateTo(t, 55)
	path := queryStrings(t, db, `SELECT file FROM pragma_database_list WHERE name = 'main'`)[0]
	rawExec(t, db, fmt.Sprintf(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < %d)
		INSERT INTO audit_log (action, user, resource_type, resource_id, old_value_json, new_value_json, ip_address,
			user_agent, timestamp)
		SELECT 'config.settings.updated', '', '', '', '', json_object('alerts', json_object(
			'webhook', json_object('url', iif(i <= %d, 'https://h.example/SENTINEL', 'https://h.example')),
			'email', json_object('username', 'SENTINEL'))), '', '', '2026-12-23T00:00:00Z' FROM n`, entries, left))
	rawExec(t, db, fmt.Sprintf(`INSERT INTO settings (key, value, updated_at) VALUES ('audit.old_addresses',
		json_object('left', %d, 'checked', %d, 'noted', %[2]d, 'changed', %d), 't')`, left, entries, entries-left))
	require.NoError(t, db.Close())
	seed, err := database.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = seed.Close() })
	require.NoError(t, seed.CleanStoredAddresses(t.Context()))
	var missed int
	require.NoError(t, seed.QueryRow(t.Context(), `SELECT COUNT(*) FROM audit_log
		WHERE new_value_json LIKE '%SENTINEL%'`).Scan(&missed))
	require.Zero(t, missed)

	recorded, err := seed.GetAuditLogs(t.Context(), database.AuditLogOptions{Action: "audit.addresses_shortened"})
	require.NoError(t, err)
	require.Len(t, recorded, 2)
	require.JSONEq(
		t,
		fmt.Sprintf(`{"entries":%d,"release":%q}`, entries, version.GetVersion()),
		recorded[0].NewValueJSON,
	)
	require.JSONEq(t, fmt.Sprintf(`{"entries":%d,"unfinished":true}`, entries-left), recorded[1].NewValueJSON)
}

// openAt55 returns the path of a database at schema 55 with entries, all with a
// secret, and with progress as the state of the first cleaning.
func openAt55(t *testing.T, entries int, progress string) string {
	t.Helper()
	db := migrateTo(t, 55)
	path := queryStrings(t, db, `SELECT file FROM pragma_database_list WHERE name = 'main'`)[0]
	addSecretEntries(t, db, entries)
	rawExec(t, db, `INSERT INTO settings (key, value, updated_at) VALUES ('audit.old_addresses', '`+progress+`', 't')
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`)
	require.NoError(t, db.Close())
	return path
}

func addSecretEntries(t *testing.T, db *sql.DB, entries int) {
	t.Helper()
	rawExec(t, db, fmt.Sprintf(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < %d)
		INSERT INTO audit_log (action, new_value_json, timestamp) SELECT 'x', '{"password":"SENTINEL"}', 't' FROM n`, entries))
}

func entriesWithSecret(t *testing.T, seed *database.DB) int {
	t.Helper()
	var left int
	require.NoError(t, seed.QueryRow(t.Context(), `SELECT COUNT(*) FROM audit_log
		WHERE new_value_json LIKE '%SENTINEL%'`).Scan(&left))
	return left
}

func recordedCounts(t *testing.T, seed *database.DB) []int {
	t.Helper()
	recorded, err := seed.GetAuditLogs(t.Context(), database.AuditLogOptions{Action: "audit.addresses_shortened"})
	require.NoError(t, err)
	counts := make([]int, 0, len(recorded))
	for _, entry := range recorded {
		var value struct{ Entries int }
		require.NoError(t, json.Unmarshal([]byte(entry.NewValueJSON), &value))
		counts = append(counts, value.Entries)
	}
	return counts
}

func TestUpgradeWithAnUnreadableProgress(t *testing.T) {
	t.Parallel()
	for _, progress := range []string{`{"left":3`, ``, `[]`, `{"left":"a","changed":"b"}`} {
		seed, err := database.Open(openAt55(t, 3, progress))
		require.NoError(t, err, progress)
		t.Cleanup(func() { _ = seed.Close() })
		_, err = seed.Exec(t.Context(), `UPDATE settings SET value = '{"left":0,"checked":3,"noted":3,"changed":"b"}'
			WHERE key = 'audit.old_addresses'`)
		require.NoError(t, err)
		require.NoError(t, seed.CleanStoredAddresses(t.Context()))
		require.Zero(t, entriesWithSecret(t, seed))
		require.Equal(t, []int{3}, recordedCounts(t, seed))
	}
}

func TestTheSecondCleaningGoesOnWhereItStopped(t *testing.T) {
	t.Parallel()
	const entries = 2*database.CleanAuditBatchSize + 1
	path := openAt55(t, entries, fmt.Sprintf(`{"left":0,"checked":%d,"noted":%[1]d,"changed":0}`, entries))
	seed, err := database.Open(path)
	require.NoError(t, err)
	require.NoError(t, seed.CleanOneAuditBatch(t.Context()))
	require.Equal(t, entries-database.CleanAuditBatchSize, entriesWithSecret(t, seed))
	require.Empty(t, recordedCounts(t, seed))
	require.NoError(t, seed.Close())

	seed, err = database.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = seed.Close() })
	require.NoError(t, seed.CleanStoredAddresses(t.Context()))
	require.Zero(t, entriesWithSecret(t, seed))
	require.Equal(t, []int{entries}, recordedCounts(t, seed))
}

func TestAuditCleaningAfterDownAndUp(t *testing.T) {
	t.Parallel()
	path := openAt55(t, 2, `{"left":0,"checked":2,"noted":2,"changed":0}`)
	seed, err := database.Open(path)
	require.NoError(t, err)
	require.NoError(t, seed.CleanStoredAddresses(t.Context()))
	require.NoError(t, seed.Close())

	db, err := sql.Open("sqlite", "file:"+path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, runGoose(t, db, func(p *goose.Provider) error {
		_, downErr := p.DownTo(t.Context(), 54)
		return downErr
	}))
	addSecretEntries(t, db, 5)
	require.NoError(t, db.Close())

	seed, err = database.Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = seed.Close() })
	require.NoError(t, seed.CleanStoredAddresses(t.Context()))
	require.Zero(t, entriesWithSecret(t, seed))
	require.ElementsMatch(t, []int{2, 5}, recordedCounts(t, seed))
}

func TestCleaningPutsTheSettingBackOnItsConnection(t *testing.T) {
	t.Parallel()
	const on, fast = 1, 2
	db, err := database.Open(dbtest.Path(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	conn, err := db.WriterForTest().Conn(t.Context())
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	setting := func() int {
		t.Helper()
		var value int
		require.NoError(t, conn.QueryRowContext(t.Context(), "PRAGMA secure_delete").Scan(&value))
		return value
	}
	require.Equal(t, fast, setting())
	refused := errors.New("refused")
	for _, want := range []error{nil, refused, context.Canceled} {
		ctx, cancel := context.WithCancel(t.Context())
		tx, beginErr := conn.BeginTx(t.Context(), nil)
		require.NoError(t, beginErr)
		require.ErrorIs(t, database.CleanWithoutTraces(ctx, tx, func() error {
			var during int
			require.NoError(t, tx.QueryRowContext(ctx, "PRAGMA secure_delete").Scan(&during))
			require.Equal(t, on, during)
			if errors.Is(want, context.Canceled) {
				cancel()
			}
			return want
		}), want)
		require.NoError(t, tx.Rollback())
		cancel()
		require.Equal(t, fast, setting(), "after %v", want)
	}
}

func TestCleaningOutlastsItsContextUntilTheSettingIsBack(t *testing.T) {
	t.Parallel()
	db, err := database.Open(dbtest.Path(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithCancel(t.Context())
	require.NoError(t, db.WithCleaningTx(ctx, func(tx *sql.Tx) error {
		cancel()
		time.Sleep(50 * time.Millisecond) // a transaction bound to ctx is rolled back meanwhile
		_, execErr := tx.ExecContext(t.Context(), "SELECT 1")
		return execErr
	}))
	require.ErrorIs(t, db.WithCleaningTx(ctx, func(*sql.Tx) error { return nil }), context.Canceled)
}

func TestCleaningStopsWaitingForTheWriter(t *testing.T) {
	t.Parallel()
	db, err := database.Open(dbtest.Path(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	busy, err := db.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = busy.Rollback() }()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	stopped := make(chan error, 1)
	go func() { stopped <- db.CleanStoredAddresses(ctx) }()
	select {
	case err = <-stopped:
		require.ErrorIs(t, err, context.DeadlineExceeded)
	case <-time.After(10 * time.Second):
		t.Fatal("it waits for the writer after its context ended")
	}
}
