package mibdb_test

import (
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/mibdb"
)

// The database upgrade takes the time of these rows for the time of the last start.
func TestLoadBuiltinOIDsWritesThemAgain(t *testing.T) {
	t.Parallel()
	conn := dbtest.Open(t).WriteConn()
	names := mibdb.New(conn)
	err := names.LoadBuiltinOIDs()
	if err != nil {
		t.Fatal(err)
	}
	_, err = conn.ExecContext(t.Context(), `UPDATE mib_oid_names SET created_at = '2026-01-01 00:00:00'`)
	if err != nil {
		t.Fatal(err)
	}
	if err = names.LoadBuiltinOIDs(); err != nil {
		t.Fatal(err)
	}
	var newest string
	if err = conn.QueryRowContext(t.Context(), `SELECT MAX(created_at) FROM mib_oid_names`).Scan(&newest); err != nil {
		t.Fatal(err)
	}
	if newest == "2026-01-01 00:00:00" {
		t.Error("the second load left the time of the first")
	}
}
