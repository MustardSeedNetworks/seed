package database

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/polling"
)

// PollingTargetRepository owns CRUD + status-update access to
// polling_targets.
type PollingTargetRepository struct {
	db *DB
}

// selectPollingTarget is the column list every read shares, so a schema change
// cannot leave one query scanning a different shape from the others.
const selectPollingTarget = `
	SELECT id, client_id, name, ip_address, snmp_version,
		credentials_id, poll_interval_seconds, enabled, collector_chain,
		found, network_prefix, network_gateway_mac, device_mac,
		found AND EXISTS (SELECT 1 FROM polling_targets own
			WHERE own.client_id = t.client_id AND own.ip_address = t.ip_address AND NOT own.found),
		found AND network_prefix = '' AND NOT EXISTS (SELECT 1 FROM devices d
			WHERE d.ip_address = t.ip_address AND COALESCE(d.mac_address, '') <> ''),
		last_polled_at, last_success_at, last_status, last_error, created_at, updated_at
	FROM polling_targets t
`

// ListEnabled returns the enabled targets across every client. This is the
// scheduler's seam and the only read that deliberately crosses tenants: the
// poller runs on behalf of the system, not a caller. Management reads use
// ListAll, which cannot cross a tenant boundary at all.
func (r *PollingTargetRepository) ListEnabled(ctx context.Context) ([]*polling.Target, error) {
	return r.queryTargets(ctx, selectPollingTarget+`
		WHERE enabled = 1
		ORDER BY name ASC
	`)
}

// ListAll returns every target owned by clientID, enabled or not. Management
// surfaces need the disabled ones — they are exactly what an operator came to
// re-enable — which the scheduler's read hides. An empty clientID is an error
// rather than "every client": the caller's tenant comes from its session
// claim, and a missing claim is a bug, not a licence to read the fleet.
func (r *PollingTargetRepository) ListAll(ctx context.Context, clientID string) ([]*polling.Target, error) {
	if clientID == "" {
		return nil, errors.New("polling_targets: client id required for ListAll")
	}
	return r.queryTargets(ctx, selectPollingTarget+`
		WHERE client_id = ?
		ORDER BY name ASC
	`, clientID)
}

// queryTargets runs a select over the shared column list and scans every row.
func (r *PollingTargetRepository) queryTargets(
	ctx context.Context, query string, args ...any,
) ([]*polling.Target, error) {
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list polling_targets: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []*polling.Target
	for rows.Next() {
		t, scanErr := scanPollingTarget(rows.Scan)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, t)
	}
	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("list polling_targets iter: %w", rowsErr)
	}
	return out, nil
}

// Get returns one polling target owned by clientID. A target belonging to
// another client is indistinguishable from one that does not exist — the
// predicate is in the WHERE clause, not in a check after the read, so there is
// no window in which the row is loaded before being rejected.
func (r *PollingTargetRepository) Get(
	ctx context.Context, clientID, id string,
) (*polling.Target, error) {
	if clientID == "" {
		return nil, errors.New("polling_targets: client id required for Get")
	}
	row := r.db.QueryRow(ctx, selectPollingTarget+`
		WHERE id = ? AND client_id = ?
	`, id, clientID)
	return scanPollingTarget(row.Scan)
}

// Create inserts a new polling target. ID + timestamps are stamped
// here if zero; the caller is expected to populate the remaining
// fields (Name, IPAddress, SNMPVersion, CollectorChain, etc.).
// Default poll interval is 300s when caller passes 0.
func (r *PollingTargetRepository) Create(ctx context.Context, t *polling.Target) error {
	if t.IPAddress == "" {
		return errors.New("polling_targets: IPAddress required")
	}
	if t.Name == "" {
		return errors.New("polling_targets: Name required")
	}
	if t.ID == "" {
		t.ID = "tgt-" + randomID()
	}
	if t.ClientID == "" {
		// No default. The owning client comes from the caller's session claim;
		// substituting one here is how a target ends up in a tenant nobody
		// chose.
		return errors.New("polling_targets: ClientID required")
	}
	if t.SNMPVersion == "" {
		t.SNMPVersion = "v2c"
	}
	if t.PollIntervalSec == 0 {
		t.PollIntervalSec = 300
	}
	if len(t.CollectorChain) == 0 {
		t.CollectorChain = polling.DefaultCollectorChain()
	}
	chainJSON, _ := json.Marshal(t.CollectorChain)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	t.CreatedAt = time.Now().UTC()
	t.UpdatedAt = t.CreatedAt
	_, err := r.db.Exec(ctx, `
		INSERT INTO polling_targets
		  (id, client_id, name, ip_address, snmp_version, credentials_id,
		   poll_interval_seconds, enabled, collector_chain,
		   found, network_prefix, network_gateway_mac, device_mac, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		t.ID, t.ClientID, t.Name, t.IPAddress, t.SNMPVersion,
		toNullString(t.CredentialsID),
		t.PollIntervalSec, t.Enabled, string(chainJSON),
		t.Found, t.Network.Prefix, t.Network.GatewayMAC, t.DeviceMAC, now, now,
	)
	if err != nil {
		return fmt.Errorf("create polling_target: %w", err)
	}
	return nil
}

// Update modifies the writable fields of a target owned by clientID (name, ip, snmp version, poll
// interval, enabled, collector chain, credentials_id). With another address the target is
// a person's own, and no longer one that a scan found. Read-only
// audit columns (created_at, last_polled_at, last_status, last_error)
// stay untouched. Returns [polling.ErrTargetNotFound] when id is
// absent — distinguishes a missing target from a SQL-level
// [sql.ErrNoRows] surface so handlers can map it to HTTP 404.
func (r *PollingTargetRepository) Update(
	ctx context.Context, clientID string, t *polling.Target,
) error {
	if t.ID == "" {
		return errors.New("polling_targets: ID required for Update")
	}
	if clientID == "" {
		return errors.New("polling_targets: client id required for Update")
	}
	chainJSON, _ := json.Marshal(t.CollectorChain)
	res, err := r.db.Exec(ctx, `
		UPDATE polling_targets SET
			name = ?, ip_address = ?, snmp_version = ?,
			credentials_id = ?, poll_interval_seconds = ?, enabled = ?,
			collector_chain = ?, updated_at = ?, edited = 1,
			found = iif(ip_address = ?, found, 0),
			network_prefix = iif(ip_address = ?, network_prefix, ''),
			network_gateway_mac = iif(ip_address = ?, network_gateway_mac, ''),
			device_mac = iif(ip_address = ?, device_mac, '')
		WHERE id = ? AND client_id = ?
	`,
		t.Name, t.IPAddress, t.SNMPVersion,
		toNullString(t.CredentialsID),
		t.PollIntervalSec, t.Enabled, string(chainJSON),
		time.Now().UTC().Format(time.RFC3339Nano),
		t.IPAddress, t.IPAddress, t.IPAddress, t.IPAddress,
		t.ID, clientID,
	)
	if err != nil {
		return fmt.Errorf("update polling_target: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return polling.ErrTargetNotFound
	}
	return nil
}

// SetNetwork notes that a scan on network has heard the device with this MAC address at
// address. The target that a scan added for the device takes network, unless there is one
// for network already. That is a target that was found for this device in the same range,
// as the router may be a new one; else one without a network, of two the enabled one that
// answered last, or the oldest. It reports whether there was one.
func (r *PollingTargetRepository) SetNetwork(
	ctx context.Context, clientID, address, mac string, network polling.Network,
) (bool, error) {
	// The MAC address is all that tells a device: two with the same one would share a target.
	// Without a network, a target does not name its device. It is younger than the device it
	// was added for: one that is older belongs to another, at the same address elsewhere.
	res, err := r.db.Exec(ctx, `
		UPDATE polling_targets SET network_prefix = ?1, network_gateway_mac = ?2, device_mac = ?5
		WHERE id = (
			SELECT t.id FROM polling_targets t
			WHERE t.client_id = ?3 AND t.ip_address = ?4 AND t.found
			  AND (t.network_prefix = ?1 AND t.device_mac = ?5 OR t.network_prefix = '' AND EXISTS (
				SELECT 1 FROM devices d WHERE d.ip_address = t.ip_address AND d.mac_address = ?5
				  AND unixepoch(d.first_seen) <= unixepoch(t.created_at)))
			  AND NOT EXISTS (
				SELECT 1 FROM polling_targets o WHERE o.client_id = t.client_id AND o.ip_address = t.ip_address
				  AND o.network_prefix = ?1 AND o.network_gateway_mac = ?2)
			ORDER BY t.network_prefix DESC, t.enabled DESC, unixepoch(t.last_success_at) DESC, t.created_at, t.id
			LIMIT 1)
	`, network.Prefix, network.GatewayMAC, clientID, address, mac)
	if err != nil {
		return false, fmt.Errorf("set the network of a polling_target: %w", err)
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// ForgetNetwork makes a target one that a person added, for every network.
func (r *PollingTargetRepository) ForgetNetwork(ctx context.Context, clientID, id string) error {
	res, err := r.db.Exec(ctx, `
		UPDATE polling_targets SET found = 0, network_prefix = '', network_gateway_mac = '', device_mac = ''
		WHERE id = ? AND client_id = ?
	`, id, clientID)
	if err != nil {
		return fmt.Errorf("forget the network of a polling_target: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return polling.ErrTargetNotFound
	}
	return nil
}

// Delete removes a polling target owned by clientID. Cascades via foreign-key
// chain on dependent rows (none today). Returns
// polling.ErrTargetNotFound when no row matched.
func (r *PollingTargetRepository) Delete(ctx context.Context, clientID, id string) error {
	if id == "" {
		return errors.New("polling_targets: ID required for Delete")
	}
	if clientID == "" {
		return errors.New("polling_targets: client id required for Delete")
	}
	res, err := r.db.Exec(ctx,
		`DELETE FROM polling_targets WHERE id = ? AND client_id = ?`, id, clientID)
	if err != nil {
		return fmt.Errorf("delete polling_target: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return polling.ErrTargetNotFound
	}
	return nil
}

// randomID returns a 12-char hex string suitable for non-secret IDs.
// crypto/rand is overkill for primary keys; we keep it for the
// uniform-distribution guarantee under contention.
func randomID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// UpdateLastPoll records the outcome of clientID's most recent poll attempt.
// errMsg may be empty on success. A poll the device answered, wholly or in
// part, also stamps last_success_at; a failure leaves it, so a failing target
// still says when it last answered. A target removed during the poll is no error.
func (r *PollingTargetRepository) UpdateLastPoll(ctx context.Context, clientID, id, status, errMsg string) error {
	if clientID == "" {
		return errors.New("polling_targets: client id required for UpdateLastPoll")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var answeredAt sql.NullString
	if polling.Answered(status) {
		answeredAt = sql.NullString{String: now, Valid: true}
	}
	_, err := r.db.Exec(ctx, `
		UPDATE polling_targets
		SET last_polled_at = ?, last_status = ?, last_error = ?, updated_at = ?,
			last_success_at = COALESCE(?, last_success_at)
		WHERE id = ? AND client_id = ?
	`,
		now,
		status,
		toNullString(errMsg),
		now,
		answeredAt,
		id,
		clientID,
	)
	if err != nil {
		return fmt.Errorf("update polling_target last poll: %w", err)
	}
	return nil
}

// scanPollingTarget reads a polling.Target row via a [sql.Row.Scan]
// or [sql.Rows.Scan] signature.
func scanPollingTarget(scan func(...any) error) (*polling.Target, error) {
	var (
		t             polling.Target
		credentialsID sql.NullString
		chainJSON     sql.NullString
		lastPolledAt  sql.NullString
		lastSuccessAt sql.NullString
		lastStatus    sql.NullString
		lastError     sql.NullString
		createdAtStr  string
		updatedAtStr  string
	)
	err := scan(
		&t.ID, &t.ClientID, &t.Name, &t.IPAddress, &t.SNMPVersion,
		&credentialsID, &t.PollIntervalSec, &t.Enabled, &chainJSON,
		&t.Found, &t.Network.Prefix, &t.Network.GatewayMAC, &t.DeviceMAC, &t.Superseded, &t.Unmatchable,
		&lastPolledAt, &lastSuccessAt, &lastStatus, &lastError, &createdAtStr, &updatedAtStr,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, polling.ErrTargetNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("scan polling_target: %w", err)
	}

	if credentialsID.Valid {
		t.CredentialsID = credentialsID.String
	}
	if chainJSON.Valid && chainJSON.String != "" {
		var chain []string
		if jsonErr := json.Unmarshal([]byte(chainJSON.String), &chain); jsonErr == nil {
			t.CollectorChain = chain
		}
	}
	if lastPolledAt.Valid {
		if parsed, parseErr := time.Parse(time.RFC3339Nano, lastPolledAt.String); parseErr == nil {
			t.LastPolledAt = parsed
		}
	}
	if lastSuccessAt.Valid {
		if parsed, parseErr := time.Parse(time.RFC3339Nano, lastSuccessAt.String); parseErr == nil {
			t.LastSuccessAt = parsed
		}
	}
	if lastStatus.Valid {
		t.LastStatus = lastStatus.String
	}
	if lastError.Valid {
		t.LastError = lastError.String
	}
	if parsed, parseErr := time.Parse(time.RFC3339Nano, createdAtStr); parseErr == nil {
		t.CreatedAt = parsed
	}
	if parsed, parseErr := time.Parse(time.RFC3339Nano, updatedAtStr); parseErr == nil {
		t.UpdatedAt = parsed
	}
	return &t, nil
}
