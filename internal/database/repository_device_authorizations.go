package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
)

// DeviceAuthorizationsRepository owns device_authorizations, the class an
// operator gave each hardware address (S6-3d).
type DeviceAuthorizationsRepository struct {
	db *DB
}

// List returns every classed device, ordered by hardware address.
func (r *DeviceAuthorizationsRepository) List(ctx context.Context) ([]discovery.DeviceAuthorization, error) {
	rows, err := r.db.Query(ctx, `SELECT mac, class, set_by, set_at FROM device_authorizations ORDER BY mac`)
	if err != nil {
		return nil, fmt.Errorf("list device_authorizations: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []discovery.DeviceAuthorization
	for rows.Next() {
		a, scanErr := scanDeviceAuthorization(rows.Scan)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Set stores a and returns the class it replaces, AuthorizationUnknown when
// the device had none. Setting AuthorizationUnknown removes the row.
func (r *DeviceAuthorizationsRepository) Set(
	ctx context.Context, a discovery.DeviceAuthorization,
) (discovery.AuthorizationClass, error) {
	before := discovery.AuthorizationUnknown
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		row := tx.QueryRowContext(ctx, `SELECT class FROM device_authorizations WHERE mac = ?`, a.MAC)
		if err := row.Scan(&before); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if a.Class == discovery.AuthorizationUnknown {
			_, err := tx.ExecContext(ctx, `DELETE FROM device_authorizations WHERE mac = ?`, a.MAC)
			return err
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO device_authorizations (mac, class, set_by, set_at) VALUES (?, ?, ?, ?)
			ON CONFLICT (mac) DO UPDATE SET
			  class = excluded.class, set_by = excluded.set_by, set_at = excluded.set_at
		`, a.MAC, string(a.Class), a.SetBy, a.SetAt.UTC().Format(time.RFC3339Nano))
		return err
	})
	if err != nil {
		return "", fmt.Errorf("set device authorization %s: %w", a.MAC, err)
	}
	return before, nil
}

func scanDeviceAuthorization(scan func(...any) error) (discovery.DeviceAuthorization, error) {
	var a discovery.DeviceAuthorization
	var setAt string
	if err := scan(&a.MAC, &a.Class, &a.SetBy, &setAt); err != nil {
		return a, fmt.Errorf("scan device_authorization: %w", err)
	}
	at, err := time.Parse(time.RFC3339Nano, setAt)
	if err != nil {
		return a, fmt.Errorf("device_authorization %s set_at %q: %w", a.MAC, setAt, err)
	}
	a.SetAt = at
	return a, nil
}
