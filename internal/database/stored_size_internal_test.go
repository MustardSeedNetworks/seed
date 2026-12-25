package database

import (
	"database/sql"
	"encoding/binary"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func inTx(t *testing.T, conn *sql.DB, do func(tx *sql.Tx)) {
	t.Helper()
	tx, err := conn.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	do(tx)
}

func TestCountingPagesAgreesWithReadingThem(t *testing.T) {
	t.Parallel()
	conn := openRaw(t, previousDatabase(t))
	fill := func(rows int, values string) {
		_, err := conn.ExecContext(t.Context(), `WITH RECURSIVE c(i) AS
			(SELECT 1 UNION ALL SELECT i + 1 FROM c WHERE i < ?) INSERT INTO `+values, rows)
		require.NoError(t, err)
	}
	compare := func() (storedSizes, storedSizes) {
		var counted, read storedSizes
		inTx(t, conn, func(tx *sql.Tx) {
			objects, err := schemaObjects(t.Context(), tx, ownObjects)
			require.NoError(t, err)
			stored, err := storedBytes(t.Context(), tx)
			require.NoError(t, err)
			counted, err = countPages(t.Context(), tx, stored, nil)
			require.NoError(t, err)
			read, err = readPages(t.Context(), tx, objects, nil)
			require.NoError(t, err)
			require.Len(t, counted.byName, len(read.byName))
		})
		return counted, read
	}

	fill(300_000, `metrics (interface_name, metric_type, value, timestamp)
		SELECT 'eth' || i % 48, 'x', i, '2026-12-01T00:00:' || i FROM c`)
	_, err := conn.ExecContext(t.Context(), "DELETE FROM metrics WHERE id % 3 = 0 OR id < 50000")
	require.NoError(t, err)
	counted, read := compare()
	require.Equal(t, read.byName, counted.byName)
	require.Less(t, counted.loose, uint64(megabyte/4), "only the schema's own pages have no name")
	require.Greater(t, counted.byName["metrics"], uint64(5*megabyte), "or its tree has no branches")

	fill(200, `logs (timestamp, level, layer, message)
		SELECT '', 'error', 'app', printf('%020000d', i) FROM c`)
	counted, read = compare()
	require.Less(t, counted.byName["logs"], read.byName["logs"])
	require.GreaterOrEqual(t, counted.byName["logs"]+counted.loose, read.byName["logs"])
}

// Most of a disk can be one table of which the update copies nothing.
func TestAnUpdateOnAFullDiskIsDecidedByWhatItNeeds(t *testing.T) {
	t.Parallel()
	path := previousDatabase(t)
	conn := openRaw(t, path)
	for _, sql := range []string{
		`INSERT INTO logs (timestamp, level, layer, message) SELECT '', 'error', 'app', 'x'`,
		// Rows longer than a page, in a table that is not copied and that no
		// migration writes to.
		`WITH RECURSIVE c(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM c WHERE i < 1000)
			INSERT INTO snmp_observations (target_id, kind, observed_at, payload_json, ingested_at)
			SELECT 'a', 'b', i, printf('%020000d', i), '' FROM c`,
	} {
		_, err := conn.ExecContext(t.Context(), sql)
		require.NoError(t, err)
	}
	provider, err := gooseProvider(conn)
	require.NoError(t, err)
	copier := newUpgradeCopier(path)
	free := uint64(1 << 40)
	copier.free = func(string) (uint64, error) { return free, nil }
	from := scalar[int64](t, conn, "SELECT MAX(version_id) FROM goose_db_version")

	whole, err := copier.withRoom(t.Context(), conn, provider, from)
	require.NoError(t, err)

	free = whole.copies + whole.room + diskReserve - megabyte
	counted, err := copier.withRoom(t.Context(), conn, provider, from)
	require.NoError(t, err, "counting pages shows that it fits")
	require.Less(t, counted.copies, whole.copies)

	free = counted.copies + counted.room + diskReserve - megabyte
	exact, err := copier.withRoom(t.Context(), conn, provider, from)
	require.NoError(t, err, "reading them shows that it fits")
	require.Less(t, exact.copies, counted.copies)

	copier.measureLimit = 3 * time.Second
	copier.progress = slowReading{}
	var noRoom *copySpaceError
	_, err = copier.withRoom(t.Context(), conn, provider, from)
	require.ErrorAs(t, err, &noRoom, "the time for reading the pages is up")
	require.ErrorContains(t, err, "free up to")
	copier.measureLimit, copier.progress = measureLimit, nil

	free = exact.copies + exact.room + diskReserve - 1
	_, err = copier.withRoom(t.Context(), conn, provider, from)
	require.ErrorAs(t, err, &noRoom)
	free = noRoom.need
	_, err = copier.withRoom(t.Context(), conn, provider, from)
	require.NoError(t, err, "the space the refusal names is enough")
}

// treeDatabase has a table, one without row numbers and an index, all with
// pages that lead to others.
func treeDatabase(t *testing.T, before string) *sql.DB {
	t.Helper()
	conn := openRaw(t, filepath.Join(t.TempDir(), "tree.db"))
	for _, sql := range []string{
		before,
		"CREATE TABLE a (id INTEGER PRIMARY KEY, x TEXT) STRICT",
		"CREATE INDEX a_x ON a(x)",
		"CREATE TABLE b (x TEXT PRIMARY KEY) STRICT, WITHOUT ROWID",
		"CREATE TABLE empty (x TEXT) STRICT",
		`WITH RECURSIVE c(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM c WHERE i < 60000)
			INSERT INTO a (x) SELECT printf('%030d', i * 7919 % 60000) FROM c`,
		"INSERT INTO b SELECT x || id FROM a",
	} {
		_, err := conn.ExecContext(t.Context(), sql)
		require.NoError(t, err, sql)
	}
	return conn
}

func TestCountingPagesOfEveryKindOfDatabase(t *testing.T) {
	t.Parallel()
	for name, before := range map[string]string{
		"smallest pages": "PRAGMA page_size = 512",
		"largest pages":  "PRAGMA page_size = 65536",
		"auto-vacuum":    "PRAGMA auto_vacuum = FULL",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			inTx(t, treeDatabase(t, before), func(tx *sql.Tx) {
				objects, err := schemaObjects(t.Context(), tx, ownObjects)
				require.NoError(t, err)
				stored, err := storedBytes(t.Context(), tx)
				require.NoError(t, err)
				counted, err := countPages(t.Context(), tx, stored, nil)
				require.NoError(t, err)
				read, err := readPages(t.Context(), tx, objects, nil)
				require.NoError(t, err)
				require.Equal(t, read.byName, counted.byName)
			})
		})
	}
}

// branch is a page that leads to children.
func branch(children ...uint32) []byte {
	page := make([]byte, 4096)
	page[0] = tableBranch
	last := len(children) - 1
	binary.BigEndian.PutUint16(page[branchCells:], uint16(last))
	binary.BigEndian.PutUint32(page[branchLastPage:], children[last])
	for i, child := range children[:last] {
		at := len(page) - pageNumber*(i+1)
		binary.BigEndian.PutUint16(page[branchHeader+i*cellPointer:], uint16(at))
		binary.BigEndian.PutUint32(page[at:], child)
	}
	return page
}

func TestADamagedTreeHasNoSize(t *testing.T) {
	t.Parallel()
	conn := treeDatabase(t, "PRAGMA page_size = 4096")
	root := scalar[uint32](t, conn, "SELECT rootpage FROM sqlite_schema WHERE name = 'a'")
	b := scalar[uint32](t, conn, "SELECT rootpage FROM sqlite_schema WHERE name = 'b'")
	pages := scalar[uint32](t, conn, "PRAGMA page_count")
	healthy := scalar[[]byte](t, conn, fmt.Sprintf("SELECT data FROM sqlite_dbpage WHERE pgno = %d", b))
	again := slices.Repeat([]uint32{b}, 400)
	for name, page := range map[string][]byte{
		"no page of a tree":        make([]byte, 4096),
		"a page past the end":      branch(pages+1, pages+2),
		"page 0":                   branch(0, 0),
		"itself, without end":      branch(root),
		"the same page repeatedly": branch(again...),
	} {
		inTx(t, conn, func(tx *sql.Tx) {
			_, err := tx.ExecContext(t.Context(), "UPDATE sqlite_dbpage SET data = ? WHERE pgno = ?", page, root)
			require.NoError(t, err)
			told := &recorder{}
			sizes, err := countPages(t.Context(), tx, 1<<30, told)
			require.NoError(t, err, name)
			require.NotContains(t, sizes.byName, "a", name)
			require.LessOrEqual(t, told.advances.Load(), int64(pages)+4*deepestTree, name)
		})
	}
	children, err := childPages(healthy)
	require.NoError(t, err)
	require.NotEmpty(t, children)
}

func FuzzChildPages(f *testing.F) {
	f.Add(branch(2, 3, 4))
	f.Add(branch(7))
	f.Add([]byte{tableLeaf, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	f.Add([]byte{indexBranch, 0, 0, 255, 255, 0, 0, 0, 0, 0, 0, 1})
	f.Add(append([]byte{indexBranch, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 1}, 255, 255))
	f.Fuzz(func(t *testing.T, data []byte) {
		children, err := childPages(data)
		if err != nil {
			require.ErrorIs(t, err, errNotATree)
			require.Empty(t, children)
			return
		}
		require.LessOrEqual(t, len(children)*cellPointer, len(data))
	})
}

type slowReading struct{}

func (slowReading) SetStarting(string) error { return nil }
func (slowReading) Advance()                 { time.Sleep(3 * time.Millisecond) }
