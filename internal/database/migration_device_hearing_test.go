package database_test

import (
	"testing"

	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

// Seed 0.309.0 did not note that a device answered SNMP only. Without a credential such a
// device must not be missed until it was heard once more.
func TestDevicesThatMayAnswerOnlySNMPAreMarked(t *testing.T) {
	t.Parallel()
	db := migrateTo(t, 59)
	_, err := db.ExecContext(t.Context(), `
		INSERT INTO device_networks (id, prefix, gateway_mac) VALUES (1, '192.0.2.0/24', '02:00:00:00:00:AA');
		INSERT INTO devices (id, ip_address, mac_address, first_seen, last_seen, network_id) VALUES
			('no MAC', '192.0.2.1', NULL, '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z', 1),
			('empty MAC', '192.0.2.2', '', '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z', 1),
			('with a MAC', '192.0.2.3', '02:00:00:00:00:01', '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z', 1)`)
	require.NoError(t, err)
	require.NoError(t, runGoose(t, db, func(p *goose.Provider) error {
		_, upErr := p.UpTo(t.Context(), 60)
		return upErr
	}))
	var marked string
	require.NoError(t, db.QueryRowContext(t.Context(),
		`SELECT group_concat(id ORDER BY id) FROM devices WHERE snmp_only`).Scan(&marked))
	require.Equal(t, "empty MAC,no MAC", marked)
}

// Seed cannot tell how it heard a device before.
func TestADeviceFromBeforeWasNotHeardOverIPv4(t *testing.T) {
	t.Parallel()
	db := migrateTo(t, 60)
	_, err := db.ExecContext(t.Context(), `INSERT INTO devices (id, ip_address, first_seen, last_seen)
		VALUES ('d', '192.0.2.1', '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z')`)
	require.NoError(t, err)
	require.NoError(t, runGoose(t, db, func(p *goose.Provider) error {
		_, upErr := p.UpTo(t.Context(), 61)
		return upErr
	}))
	var overIPv4 bool
	require.NoError(t, db.QueryRowContext(t.Context(), `SELECT heard_over_ipv4 FROM devices`).Scan(&overIPv4))
	require.False(t, overIPv4)
}
