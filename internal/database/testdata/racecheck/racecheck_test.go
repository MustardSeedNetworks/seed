// Package racecheck holds data races made on purpose, around Seed's own use of
// SQLite. scripts/check-race-detector.sh runs each one and fails unless the
// race detector reports it. `./...` skips testdata, so nothing else runs them.
package racecheck

import (
	"context"
	"database/sql/driver"
	"path/filepath"
	"sync"
	"testing"

	"modernc.org/sqlite"

	"github.com/MustardSeedNetworks/seed/internal/database"
)

func open(t *testing.T) *database.DB {
	t.Helper()
	db, err := database.Open(filepath.Join(t.TempDir(), "race.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func query(t *testing.T, db *database.DB, statement string) {
	var n int
	if err := db.QueryRow(context.Background(), statement).Scan(&n); err != nil {
		t.Error(err)
	}
}

// TestControl shares nothing without a lock. A report here is a false alarm.
func TestControl(t *testing.T) {
	db := open(t)
	var mu sync.Mutex
	var wg sync.WaitGroup
	total := 0
	for range 4 {
		wg.Go(func() {
			query(t, db, "SELECT 1")
			mu.Lock()
			total++
			mu.Unlock()
		})
	}
	wg.Wait()
	if total != 4 {
		t.Fatalf("total %d, want 4", total)
	}
}

// Each goroutine writes after its last query, so no lock the query took orders
// the two writes, whichever runs first.
func TestRaceAroundAQuery(t *testing.T) {
	db := open(t)
	var wg sync.WaitGroup
	total := 0
	for range 2 {
		wg.Go(func() {
			query(t, db, "SELECT 1")
			total++
		})
	}
	wg.Wait()
	t.Log(total)
}

// SQLite calls the function while the other goroutine writes the same variable.
func TestRaceInAFunctionSQLiteCalls(t *testing.T) {
	calls := 0
	sqlite.MustRegisterScalarFunction("race_count", 0,
		func(*sqlite.FunctionContext, []driver.Value) (driver.Value, error) {
			calls++
			return int64(1), nil
		})
	db := open(t)
	var wg sync.WaitGroup
	wg.Go(func() { calls++ })
	query(t, db, "SELECT race_count()")
	wg.Wait()
	t.Log(calls)
}

// The same through a row hook, which SQLite calls for each changed row.
func TestRaceInARowHook(t *testing.T) {
	rows := 0
	db := open(t)
	ctx := context.Background()
	if _, err := db.Exec(ctx, "CREATE TABLE race_rows (n INTEGER)"); err != nil {
		t.Fatal(err)
	}
	conn, err := db.WriteConn().Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	err = conn.Raw(func(c any) error {
		c.(sqlite.HookRegisterer).RegisterPreUpdateHook(func(sqlite.SQLitePreUpdateData) { rows++ })
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Go(func() { rows++ })
	if _, err = conn.ExecContext(ctx, "INSERT INTO race_rows VALUES (1)"); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	_ = conn.Close()
	t.Log(rows)
}

// The driver copies an argument while the other goroutine still changes it.
func TestRaceOnAnArgument(t *testing.T) {
	db := open(t)
	ctx := context.Background()
	if _, err := db.Exec(ctx, "CREATE TABLE race_blobs (v BLOB)"); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 64)
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := range buf {
			buf[i]++
		}
	})
	if _, err := db.Exec(ctx, "INSERT INTO race_blobs VALUES (?)", buf); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
}
