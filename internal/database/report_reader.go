package database

import (
	"context"
	"database/sql"
)

// querier runs a read that returns rows: [DB] on the read pool, reportReader on
// the connection kept for reports.
type querier interface {
	Query(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// reportReader reads on [DB]'s reportConn. That is one connection, so a caller
// must finish one result before it asks for the next.
type reportReader struct {
	db *DB
}

func (r reportReader) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return r.db.queryOn(ctx, r.db.reportConn, query, args...)
}

func (r reportReader) QueryRow(ctx context.Context, query string, args ...any) *sql.Row {
	r.db.mu.RLock()
	defer r.db.mu.RUnlock()

	return r.db.reportConn.QueryRowContext(ctx, query, args...)
}
