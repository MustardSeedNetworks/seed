package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/MustardSeedNetworks/seed/internal/identity/users"
)

// asCaller runs write in one transaction, after checking there that the session
// it is made from is in force and its user has the same role. Without a caller
// on ctx it only runs write.
func (db *DB) asCaller(ctx context.Context, write func(tx *sql.Tx) error) error {
	tx, err := db.beginAsCaller(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err = write(tx); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// beginAsCaller opens a write transaction and refuses it with
// users.ErrSessionEnded when ctx names a caller whose session has ended or
// whose role has changed.
func (db *DB) beginAsCaller(ctx context.Context) (*sql.Tx, error) {
	tx, err := db.writeConn.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin: %w", err)
	}
	c, ok := users.CallerFromContext(ctx)
	if !ok {
		return tx, nil
	}
	var inForce bool
	err = tx.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM users WHERE username = ? AND is_active = 1 AND token_version = ? AND role = ?)`,
		c.Username, c.Epoch, c.Role).Scan(&inForce)
	switch {
	case err != nil:
		err = fmt.Errorf("check the session: %w", err)
	case !inForce:
		err = users.ErrSessionEnded
	default:
		return tx, nil
	}
	return nil, errors.Join(err, tx.Rollback())
}
