package database

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

// measureLimit ends the measuring. An update waits longer, but the operator is
// better told soon to make room.
const measureLimit = 10 * time.Minute

// storedSizes is how large the tables and indexes are, by name.
type storedSizes struct {
	byName map[string]uint64
	// loose is what no name is known for, such as the parts of long rows that did
	// not fit into a page. Any table may own it.
	loose uint64
}

// of is at least the size of those objects that are wanted.
func (s storedSizes) of(objects []schemaObject, wanted func(schemaObject) bool) uint64 {
	var size uint64
	found := false
	for _, o := range objects {
		if wanted(o) {
			size += s.byName[o.name]
			found = true
		}
	}
	if found {
		size += s.loose
	}
	return size
}

// storedBytes is what the database holds, its unused pages left out.
func storedBytes(ctx context.Context, tx *sql.Tx) (uint64, error) {
	var stored uint64
	if err := tx.QueryRowContext(ctx, `SELECT (page_count - freelist_count) * page_size
		FROM pragma_page_count, pragma_freelist_count, pragma_page_size`).Scan(&stored); err != nil {
		return 0, fmt.Errorf("read the size of the database: %w", err)
	}
	return stored, nil
}

// countPages learns the sizes from the pages that lead to the rows, about one in
// a hundred, and tells p of each. stored is from storedBytes.
func countPages(ctx context.Context, tx *sql.Tx, stored uint64, p Progress) (storedSizes, error) {
	pages := &pageReader{tx: tx, progress: p}
	var pageSize uint64
	if err := tx.QueryRowContext(ctx, `SELECT page_size, page_count FROM pragma_page_size, pragma_page_count`).
		Scan(&pageSize, &pages.left); err != nil {
		return storedSizes{}, fmt.Errorf("read the size of the database: %w", err)
	}
	roots := map[string]uint32{}
	if err := eachRow(ctx, tx, func(rows *sql.Rows) error {
		var name string
		var root uint32
		err := rows.Scan(&name, &root)
		roots[name] = root
		return err
	}, `SELECT name, rootpage FROM main.sqlite_schema WHERE rootpage > 0`); err != nil {
		return storedSizes{}, fmt.Errorf("read the schema: %w", err)
	}
	sizes := storedSizes{byName: make(map[string]uint64, len(roots)), loose: stored}
	for name, root := range roots {
		count, err := pages.inTree(ctx, root)
		if errors.Is(err, errNotATree) {
			continue // the damage is for the migration to report
		}
		if err != nil {
			return storedSizes{}, fmt.Errorf("measure %s: %w", name, err)
		}
		sizes.byName[name] = count * pageSize
		sizes.loose -= min(sizes.loose, count*pageSize)
	}
	return sizes, nil
}

// SQLite's file format: a page of a tree starts with its kind. One that leads to
// others has the number of its cells, the last page it leads to, and where each
// cell lies, which starts with the page that the cell leads to.
const (
	indexBranch    = 2
	tableBranch    = 5
	indexLeaf      = 10
	tableLeaf      = 13
	branchCells    = 3
	branchLastPage = 8
	branchHeader   = 12
	cellPointer    = 2
	pageNumber     = 4
	deepestTree    = 20 // what SQLite accepts
)

var errNotATree = errors.New("a page is not part of a table or an index")

type pageReader struct {
	tx       *sql.Tx
	progress Progress
	// left is how many pages of the database are not counted yet. A damaged tree
	// can lead to the same page again and again.
	left uint64
}

func (r *pageReader) count(pages uint64) (uint64, error) {
	if pages > r.left {
		return 0, errNotATree
	}
	r.left -= pages
	return pages, nil
}

// inTree counts the pages of a tree without reading its leaves, which are all
// equally deep.
func (r *pageReader) inTree(ctx context.Context, root uint32) (uint64, error) {
	height := 0
	for page := root; ; height++ {
		children, err := r.children(ctx, page)
		if err != nil {
			return 0, err
		}
		if len(children) == 0 {
			break
		}
		if height == deepestTree {
			return 0, errNotATree
		}
		page = children[0]
	}
	return r.below(ctx, root, height)
}

// below counts page and what it leads to; the leaves are height levels down.
func (r *pageReader) below(ctx context.Context, page uint32, height int) (uint64, error) {
	if height == 0 {
		return r.count(1)
	}
	children, err := r.children(ctx, page)
	if err != nil {
		return 0, err
	}
	if height == 1 {
		return r.count(1 + uint64(len(children)))
	}
	count, err := r.count(1)
	if err != nil {
		return 0, err
	}
	for _, child := range children {
		pages, belowErr := r.below(ctx, child, height-1)
		if belowErr != nil {
			return 0, belowErr
		}
		count += pages
	}
	return count, nil
}

// children are the pages that page leads to, none for a leaf.
func (r *pageReader) children(ctx context.Context, page uint32) ([]uint32, error) {
	var data []byte
	err := r.tx.QueryRowContext(ctx, `SELECT data FROM sqlite_dbpage('main') WHERE pgno = ?`, page).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotATree // past the end of the database
	}
	if err != nil {
		return nil, err
	}
	advance(r.progress)
	return childPages(data)
}

// childPages reads the page numbers out of a page. data can be anything.
func childPages(data []byte) ([]uint32, error) {
	if len(data) < branchHeader {
		return nil, errNotATree
	}
	switch data[0] {
	case indexLeaf, tableLeaf:
		return nil, nil
	case indexBranch, tableBranch:
	default:
		return nil, errNotATree
	}
	cells := int(binary.BigEndian.Uint16(data[branchCells:]))
	if branchHeader+cells*cellPointer > len(data) {
		return nil, errNotATree
	}
	children := make([]uint32, 0, cells+1)
	for i := range cells {
		at := int(binary.BigEndian.Uint16(data[branchHeader+i*cellPointer:]))
		if at+pageNumber > len(data) {
			return nil, errNotATree
		}
		children = append(children, binary.BigEndian.Uint32(data[at:]))
	}
	return append(children, binary.BigEndian.Uint32(data[branchLastPage:])), nil
}

// readPages learns the sizes from every page of the objects.
func readPages(ctx context.Context, tx *sql.Tx, objects []schemaObject, p Progress) (storedSizes, error) {
	sizes := storedSizes{byName: make(map[string]uint64, len(objects))}
	for _, o := range objects {
		if o.kind != "table" && o.kind != "index" {
			continue
		}
		size, err := pagesSize(ctx, tx, o.name, p)
		if err != nil {
			return storedSizes{}, fmt.Errorf("measure %s: %w", o.name, err)
		}
		sizes.byName[o.name] = size
	}
	return sizes, nil
}

func pagesSize(ctx context.Context, tx *sql.Tx, name string, p Progress) (uint64, error) {
	pages, err := tx.QueryContext(ctx, "SELECT pgsize FROM dbstat WHERE name = ?", name)
	if err != nil {
		return 0, err
	}
	defer func() { _ = pages.Close() }()
	var size uint64
	for pages.Next() {
		var bytes uint64
		if err = pages.Scan(&bytes); err != nil {
			return 0, err
		}
		size += bytes
		advance(p)
	}
	return size, pages.Err()
}
