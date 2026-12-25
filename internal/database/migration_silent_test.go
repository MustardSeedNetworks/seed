package database_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// An update undoes a release that shows no progress for 60 seconds while it
// starts, and a migration's progress is the rows it writes. SQLite reports none
// during the statements below, however long they take. On a table that is
// already there each one needs a comment line right above it,
//
//	-- silent: <why this takes far less than 60 seconds on a large install>
//
// with a measurement if the table can grow large. Otherwise split the work, or
// do it after the start in portions, as retireOldMetrics does.
//
// A DELETE without WHERE is not silent but slow: while its rows are reported,
// SQLite removes them one by one, a hundred times slower. On a large table give it
// a migration of its own that has the line
//
//	-- unreported: <the time it takes on a large install, far less than 60 seconds>
//
// which runs without reporting rows.
//
// The test knows forms, not meaning: an UPDATE that looks through a large table
// for a few rows is just as silent. The review of a migration is the real check.

// lastExemptMigration is the last one released before the rule. A released
// migration does not change.
const lastExemptMigration = 54

const silentMark = "-- silent: "

func silentOnTable() []*regexp.Regexp {
	return []*regexp.Regexp{
		regexp.MustCompile(`(?is)^CREATE\s+(?:UNIQUE\s+)?INDEX\s.*?\sON\s+["\[]?(\w+)`),
		regexp.MustCompile(`(?is)^DROP\s+TABLE\s+(?:IF\s+EXISTS\s+)?["\[]?(\w+)`),
		regexp.MustCompile(`(?is)^ALTER\s+TABLE\s+["\[]?(\w+)["\]]?\s+(?:ADD|DROP)\b`),
	}
}

func silentAlways() []*regexp.Regexp {
	return []*regexp.Regexp{
		regexp.MustCompile(`(?is)^DROP\s+INDEX\b`),
		regexp.MustCompile(`(?is)^(?:VACUUM|REINDEX|ANALYZE)\b`),
		regexp.MustCompile(`(?is)^CREATE\s+(?:TEMP\w*\s+)?TABLE\b[^(]*?\sAS\s+(?:SELECT|WITH|VALUES)\b`),
		// No row is written until all of them are read.
		regexp.MustCompile(`(?is)^(?:INSERT|REPLACE|WITH|UPDATE|DELETE)\b.*` +
			`\b(?:GROUP\s+BY|ORDER\s+BY|DISTINCT|UNION\s+(?:SELECT|VALUES)|OVER\s*[\w(]|NOT\s+IN\s*\(\s*SELECT)\b`),
	}
}

var (
	createsTable = regexp.MustCompile(`(?is)^CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?["\[]?(\w+)`)
	fillsTable   = regexp.MustCompile(`(?is)\bINTO\s+["\[]?(\w+)`)
	comments     = regexp.MustCompile(`--[^\n]*`)
)

// silentStatements returns the statements of a migration's Up half that report
// no progress on rows that were there and do not say why that is short.
func silentStatements(migration string) []string {
	up, _, _ := strings.Cut(migration, "-- +goose Down")
	var found, empty []string // empty: tables it makes and has not filled
	for statement := range strings.SplitSeq(strings.TrimSpace(comments.ReplaceAllStringFunc(up, func(c string) string {
		return strings.ReplaceAll(c, ";", ",")
	})), ";") {
		sql := strings.TrimSpace(comments.ReplaceAllString(statement, ""))
		_, reason, _ := strings.Cut(statement, silentMark)
		reason, _, _ = strings.Cut(reason, "\n")
		if isSilent(sql, empty) && strings.TrimSpace(reason) == "" {
			found = append(found, sql)
		}
		if made := createsTable.FindStringSubmatch(sql); made != nil {
			empty = append(empty, made[1])
		}
		if filled := fillsTable.FindStringSubmatch(sql); filled != nil {
			empty = slices.DeleteFunc(empty, func(t string) bool { return t == filled[1] })
		}
	}
	return found
}

func isSilent(sql string, empty []string) bool {
	for _, form := range silentOnTable() {
		if table := form.FindStringSubmatch(sql); table != nil {
			return !slices.Contains(empty, table[1])
		}
	}
	return slices.ContainsFunc(silentAlways(), func(form *regexp.Regexp) bool { return form.MatchString(sql) })
}

func TestMigrationsGiveAReasonForSilentStatements(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	require.Greater(t, len(files), lastExemptMigration-1)
	for _, file := range files {
		number, _, _ := strings.Cut(filepath.Base(file), "_")
		version, numErr := strconv.Atoi(number)
		require.NoError(t, numErr)
		if version <= lastExemptMigration {
			continue
		}
		data, readErr := os.ReadFile(file)
		require.NoError(t, readErr)
		require.Empty(t, silentStatements(string(data)),
			"%s: give a reason in a line %q above each, see migration_silent_test.go", file, silentMark)
	}
}

const unreportedMark = "-- unreported: "

// onlyEmpties reports whether a migration does nothing on its way up but empty
// one table, which is all that the line is for.
func onlyEmpties(migration string) bool {
	up, _, _ := strings.Cut(migration, "-- +goose Down")
	return emptiesTable.MatchString(strings.TrimSpace(comments.ReplaceAllString(up, "")))
}

var emptiesTable = regexp.MustCompile(`(?i)^DELETE\s+FROM\s+["\[]?\w+["\]]?\s*;?$`)

func TestOnlyAMigrationThatEmptiesATableGoesUnreported(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	for _, file := range files {
		data, readErr := os.ReadFile(file)
		require.NoError(t, readErr)
		if strings.Contains(string(data), unreportedMark) {
			require.True(t, onlyEmpties(string(data)),
				"%s: %q is for a migration that has one DELETE without WHERE and nothing else", file, unreportedMark)
		}
	}

	for sql, want := range map[string]bool{
		"DELETE FROM logs;":                      true,
		"-- why; and how\ndelete from \"logs\"":  true,
		"DELETE FROM logs WHERE at < 5;":         false,
		"DELETE FROM logs; DELETE FROM metrics;": false,
		"UPDATE logs SET at = 1;":                false,
		"DELETE FROM logs; DROP INDEX logs_at;":  false,
		"DELETE FROM logs RETURNING at;":         false,
		"DELETE FROM logs;\n-- +goose Down\nx;":  true,
	} {
		require.Equal(t, want, onlyEmpties("-- +goose Up\n"+unreportedMark+"2 s\n"+sql), sql)
	}
}

func TestSilentStatementsAreFound(t *testing.T) {
	t.Parallel()
	const reason = silentMark + "one row per rule, 0.1 s with a million\n"
	for name, tc := range map[string]struct {
		sql  string
		want int
	}{
		"index on a table that was there": {`CREATE INDEX logs_at ON logs(at);`, 1},
		"unique index":                    {`create unique index if not exists logs_at on "logs"(at);`, 1},
		"partial index over lines":        {"CREATE INDEX a\n  ON logs(at)\n  WHERE at > 0;", 1},
		"index on a new table":            {`CREATE TABLE n (a TEXT) STRICT; CREATE INDEX n_a ON n(a);`, 0},
		"index on a new table with rows":  {`CREATE TABLE n (a TEXT); INSERT INTO n SELECT a FROM logs; CREATE INDEX n_a ON n(a);`, 1},
		"drop index":                      {`DROP INDEX logs_at;`, 1},
		"drop table":                      {`DROP TABLE IF EXISTS logs;`, 1},
		"add column":                      {`ALTER TABLE logs ADD COLUMN x TEXT;`, 1},
		"drop column":                     {`ALTER TABLE logs DROP COLUMN x;`, 1},
		"rename":                          {`ALTER TABLE logs RENAME TO logs2;`, 0},
		"vacuum":                          {`VACUUM;`, 1},
		"create table as":                 {`CREATE TABLE n AS SELECT * FROM logs;`, 1},
		"plain table":                     {`CREATE TABLE n (saved_as TEXT) STRICT;`, 0},
		"grouped insert":                  {`INSERT INTO n SELECT a, COUNT(*) FROM logs GROUP BY a;`, 1},
		"union":                           {`INSERT INTO n SELECT a FROM logs UNION SELECT a FROM old;`, 1},
		"window":                          {`INSERT INTO n SELECT row_number() OVER (PARTITION BY a) FROM logs;`, 1},
		"not in":                          {`DELETE FROM logs WHERE a NOT IN (SELECT a FROM n);`, 1},
		"union all":                       {`INSERT INTO n SELECT a FROM logs UNION ALL SELECT a FROM old;`, 0},
		"rows":                            {`INSERT INTO n SELECT a FROM logs; UPDATE logs SET a = 1; DELETE FROM logs;`, 0},
		"a reason":                        {"DELETE FROM a;\n" + reason + "DROP INDEX logs_at;", 0},
		"a reason counts once":            {reason + "DROP INDEX logs_at; DROP INDEX logs_by;", 1},
		"an empty reason":                 {silentMark + "\nDROP INDEX logs_at;", 1},
		"only in a comment":               {"-- DROP TABLE logs;\nDELETE FROM logs;", 0},
		"only on the way down":            {"DELETE FROM logs;\n-- +goose Down\nDROP TABLE logs;", 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			found := silentStatements("-- 00099: a test\n-- +goose Up\n" + tc.sql)
			require.Len(t, found, tc.want, fmt.Sprint(found))
		})
	}
}
