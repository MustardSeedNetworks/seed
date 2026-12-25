package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/security/vulntriage"
)

// VulnerabilityFinding is one CVE a scan pass found on a device.
type VulnerabilityFinding struct {
	CVEID             string
	Severity          string
	CVSSScore         float64
	Description       string
	AffectedComponent string
	AffectedVersion   string
}

// VulnerabilityRepository persists vulnerability scan passes into
// device_vulnerabilities, the table report generation and export read. It
// implements vulntriage.Store.
type VulnerabilityRepository struct {
	db *DB
}

// RecordScan stores one completed scan pass of a device. Each finding is
// upserted on (device_id, cve_id): a re-reported finding keeps its first
// detection time and its status, and a resolved one reopens, unless it was moved to
// the device's record with a MAC address and that one still counts: see stillMoved.
// Findings the pass no longer reports are resolved at scannedAt, whatever their triage
// state, and so are those of the same device's record without a MAC address: see
// moveFindings.
// Each reopen and resolve is written to the history with no actor.
func (r *VulnerabilityRepository) RecordScan(
	ctx context.Context, deviceID string, findings []VulnerabilityFinding, scannedAt time.Time,
) error {
	at := scannedAt.UTC().Format(time.RFC3339)
	return r.db.WithTx(ctx, func(tx *sql.Tx) error {
		records, err := recordsOfDevice(ctx, tx, deviceID, scannedAt)
		if err != nil {
			return err
		}
		moved, err := stillMoved(ctx, tx, deviceID, records)
		if err != nil {
			return err
		}
		kept := slices.DeleteFunc(slices.Clone(findings), func(f VulnerabilityFinding) bool {
			return slices.Contains(moved, f.CVEID)
		})
		cveIDs := make([]string, 0, len(kept))
		for i := range kept {
			cveIDs = append(cveIDs, kept[i].CVEID)
		}
		reported, err := json.Marshal(cveIDs)
		if err != nil {
			return fmt.Errorf("encoding reported CVE ids: %w", err)
		}
		if _, execErr := tx.ExecContext(ctx, `
			INSERT INTO vulnerability_status_history
				(vulnerability_id, from_status, to_status, changed_at)
			SELECT id, status, ?, ? FROM device_vulnerabilities
			WHERE device_id = ? AND status = ?
			  AND cve_id IN (SELECT value FROM json_each(?))
		`, vulntriage.StatusNew, at, deviceID, vulntriage.StatusResolved, string(reported),
		); execErr != nil {
			return fmt.Errorf("recording reopened findings on device %s: %w", deviceID, execErr)
		}
		if err = upsertFindings(ctx, tx, deviceID, kept, at); err != nil {
			return err
		}
		if _, execErr := tx.ExecContext(ctx, `
			INSERT INTO vulnerability_status_history
				(vulnerability_id, from_status, to_status, changed_at)
			SELECT id, status, ?, ? FROM device_vulnerabilities
			WHERE device_id = ? AND status != ?
			  AND cve_id NOT IN (SELECT value FROM json_each(?))
		`, vulntriage.StatusResolved, at, deviceID, vulntriage.StatusResolved, string(reported),
		); execErr != nil {
			return fmt.Errorf("recording resolved findings on device %s: %w", deviceID, execErr)
		}
		if _, execErr := tx.ExecContext(ctx, `
			UPDATE device_vulnerabilities SET status = ?, resolved_at = ?
			WHERE device_id = ? AND status != ?
			  AND cve_id NOT IN (SELECT value FROM json_each(?))
		`, vulntriage.StatusResolved, at, deviceID, vulntriage.StatusResolved, string(reported),
		); execErr != nil {
			return fmt.Errorf("resolving findings no longer reported on device %s: %w", deviceID, execErr)
		}
		if records.withMAC != deviceID {
			return nil
		}
		return moveFindings(ctx, tx, records, scannedAt)
	})
}

const (
	// movedReason comes before the MAC address of the record a finding moved to.
	movedReason = "moved to "

	// sameDeviceTime is how long before a scan a record without a MAC address may
	// have been heard to be the device scanned.
	sameDeviceTime = 24 * time.Hour
)

// upsertFindings stores what a scan at at reported, reopening the resolved ones.
func upsertFindings(
	ctx context.Context, tx *sql.Tx, deviceID string, findings []VulnerabilityFinding, at string,
) error {
	for i := range findings {
		f := &findings[i]
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO device_vulnerabilities
				(device_id, cve_id, severity, cvss_score, description,
				 affected_component, affected_version, detected_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(device_id, cve_id) DO UPDATE SET
				severity = excluded.severity,
				cvss_score = excluded.cvss_score,
				description = excluded.description,
				affected_component = excluded.affected_component,
				affected_version = excluded.affected_version,
				status = CASE WHEN status = ? THEN ? ELSE status END,
				resolved_at = NULL
		`, deviceID, f.CVEID, f.Severity, f.CVSSScore, toNullString(f.Description),
			toNullString(f.AffectedComponent), toNullString(f.AffectedVersion), at,
			vulntriage.StatusResolved, vulntriage.StatusNew,
		); err != nil {
			return fmt.Errorf("recording %s on device %s: %w", f.CVEID, deviceID, err)
		}
	}
	return nil
}

// deviceRecords are the two records of a device that was heard with and without its
// MAC address. They are empty if it has only one.
type deviceRecords struct {
	withMAC, withoutMAC, mac string
}

// recordsOfDevice looks for the other record of the device that deviceID belongs to.
// Two records are one device only if both were heard at the address in the last day
// and no other device could have had it.
func recordsOfDevice(
	ctx context.Context, tx *sql.Tx, deviceID string, scannedAt time.Time,
) (deviceRecords, error) {
	var records deviceRecords
	err := tx.QueryRowContext(ctx, `
		SELECT m.id, w.id, m.mac_address
		FROM devices m JOIN devices w ON w.ip_address = m.ip_address AND w.network_id = m.network_id
		WHERE ?1 IN (m.id, w.id) AND COALESCE(m.mac_address, '') != '' AND m.last_seen >= ?2
		  AND COALESCE(w.mac_address, '') = '' AND w.id NOT LIKE '__:__:__:__:__:__' AND w.last_seen >= ?2
		  AND NOT EXISTS (
			SELECT 1 FROM devices o
			WHERE o.ip_address = m.ip_address AND o.id != m.id AND COALESCE(o.mac_address, '') != ''
			  AND COALESCE(o.network_id, m.network_id) = m.network_id AND o.last_seen >= ?2)
		ORDER BY w.last_seen DESC, w.id LIMIT 1
	`, deviceID, scannedAt.Add(-sameDeviceTime).UTC().Format(time.RFC3339),
	).Scan(&records.withMAC, &records.withoutMAC, &records.mac)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return deviceRecords{}, fmt.Errorf("looking for the other record of device %s: %w", deviceID, err)
	}
	return records, nil
}

// stillMoved are the CVEs whose findings on deviceID, a record without a MAC address,
// moved to the record that is still the same device. A scan of deviceID must not open
// them again: the scans of the other record decide. Once the two are no longer known
// to be one device, nothing holds them back.
func stillMoved(
	ctx context.Context, tx *sql.Tx, deviceID string, records deviceRecords,
) ([]string, error) {
	if records.withoutMAC != deviceID {
		return nil, nil
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT v.cve_id FROM device_vulnerabilities v
		JOIN vulnerability_status_history h ON h.id = (
			SELECT MAX(id) FROM vulnerability_status_history WHERE vulnerability_id = v.id)
		WHERE v.device_id = ? AND v.status = ? AND h.actor IS NULL AND h.reason = ?
	`, deviceID, vulntriage.StatusResolved, movedReason+records.mac)
	if err != nil {
		return nil, fmt.Errorf("listing the moved findings of device %s: %w", deviceID, err)
	}
	defer func() { _ = rows.Close() }()
	var moved []string
	for rows.Next() {
		var cve string
		if err = rows.Scan(&cve); err != nil {
			return nil, fmt.Errorf("scanning a moved finding of device %s: %w", deviceID, err)
		}
		moved = append(moved, cve)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("listing the moved findings of device %s: %w", deviceID, err)
	}
	return moved, nil
}

// moveFindings closes the open findings of a device's record without a MAC address
// after a scan of the one with it, as nothing scans the first again once discovery
// forgets it. An acknowledged finding is acknowledged on the other record as well,
// unless someone has decided otherwise there since.
func moveFindings(ctx context.Context, tx *sql.Tx, records deviceRecords, scannedAt time.Time) error {
	at := scannedAt.UTC().Format(time.RFC3339)
	deviceID, from := records.withMAC, records.withoutMAC
	for _, step := range []struct {
		query string
		args  []any
	}{
		{`
			INSERT INTO vulnerability_status_history
				(vulnerability_id, from_status, to_status, actor, reason, changed_at)
			SELECT here.id, here.status, h.to_status, h.actor, h.reason, h.changed_at
			FROM device_vulnerabilities there
			JOIN device_vulnerabilities here ON here.cve_id = there.cve_id AND here.device_id = ?1
			JOIN vulnerability_status_history h ON h.id = (
				SELECT MAX(id) FROM vulnerability_status_history
				WHERE vulnerability_id = there.id AND to_status = ?4)
			WHERE there.device_id = ?2 AND there.status = ?4 AND there.detected_at < ?3 AND here.status = ?5
			  AND NOT EXISTS (
				SELECT 1 FROM vulnerability_status_history
				WHERE vulnerability_id = here.id AND actor IS NOT NULL AND changed_at >= h.changed_at)
		`, []any{deviceID, from, at, vulntriage.StatusAcknowledged, vulntriage.StatusNew}},
		{`
			UPDATE device_vulnerabilities SET status = ?2
			WHERE device_id = ?1 AND status = ?3 AND ?2 = (
				SELECT to_status FROM vulnerability_status_history
				WHERE vulnerability_id = device_vulnerabilities.id ORDER BY id DESC LIMIT 1)
		`, []any{deviceID, vulntriage.StatusAcknowledged, vulntriage.StatusNew}},
		{`
			INSERT INTO vulnerability_status_history
				(vulnerability_id, from_status, to_status, reason, changed_at)
			SELECT id, status, ?, ?, ? FROM device_vulnerabilities
			WHERE device_id = ? AND status IN (?, ?) AND detected_at < ?
		`, []any{
			vulntriage.StatusResolved, movedReason + records.mac, at,
			from, vulntriage.StatusNew, vulntriage.StatusAcknowledged, at,
		}},
		{`
			UPDATE device_vulnerabilities SET status = ?, resolved_at = ?
			WHERE device_id = ? AND status IN (?, ?) AND detected_at < ?
		`, []any{
			vulntriage.StatusResolved, at, from, vulntriage.StatusNew, vulntriage.StatusAcknowledged, at,
		}},
	} {
		if _, err := tx.ExecContext(ctx, step.query, step.args...); err != nil {
			return fmt.Errorf("moving the findings of device %s to %s: %w", from, deviceID, err)
		}
	}
	return nil
}

// ListFindings returns persisted findings, most severe first.
func (r *VulnerabilityRepository) ListFindings(
	ctx context.Context, opts vulntriage.ListOptions,
) ([]vulntriage.Finding, error) {
	query := `
		SELECT v.id, v.device_id, d.ip_address, COALESCE(d.hostname, ''), v.cve_id,
		       COALESCE(v.severity, ''), COALESCE(v.cvss_score, 0),
		       COALESCE(v.description, ''), COALESCE(v.affected_component, ''),
		       COALESCE(v.affected_version, ''), v.status, v.detected_at, v.resolved_at,
		       CASE v.status WHEN 'resolved' THEN COALESCE((
				SELECT reason FROM vulnerability_status_history
				WHERE vulnerability_id = v.id ORDER BY id DESC LIMIT 1), '') ELSE '' END
		FROM device_vulnerabilities v
		JOIN devices d ON d.id = v.device_id
		WHERE 1=1`
	var args []any
	if opts.Status != "" {
		query += " AND v.status = ?"
		args = append(args, opts.Status)
	}
	if opts.DeviceIP != "" {
		query += " AND d.ip_address = ?"
		args = append(args, opts.DeviceIP)
	}
	query += " ORDER BY v.cvss_score DESC, v.id"
	if opts.Limit > 0 {
		query += sqlLimit
		args = append(args, opts.Limit)
	}
	if opts.Offset > 0 {
		query += sqlOffset
		args = append(args, opts.Offset)
	}

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("listing vulnerability findings: %w", err)
	}
	defer rows.Close()

	var out []vulntriage.Finding
	for rows.Next() {
		var (
			v        vulntriage.Finding
			detected string
			resolved sql.NullString
			reason   string
		)
		if err = rows.Scan(&v.ID, &v.DeviceID, &v.DeviceIP, &v.Hostname, &v.CVEID,
			&v.Severity, &v.CVSSScore, &v.Description, &v.AffectedComponent,
			&v.AffectedVersion, &v.Status, &detected, &resolved, &reason); err != nil {
			return nil, fmt.Errorf("scanning vulnerability finding: %w", err)
		}
		if v.DetectedAt, err = time.Parse(time.RFC3339, detected); err != nil {
			return nil, fmt.Errorf("parsing detected_at of finding %d: %w", v.ID, err)
		}
		if resolved.Valid {
			t, parseErr := time.Parse(time.RFC3339, resolved.String)
			if parseErr != nil {
				return nil, fmt.Errorf("parsing resolved_at of finding %d: %w", v.ID, parseErr)
			}
			v.ResolvedAt = &t
		}
		v.MovedTo, _ = movedTo(v.Status, "", reason)
		out = append(out, v)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating vulnerability findings: %w", err)
	}
	return out, nil
}

// SetStatus applies an operator's triage decision and records it in the
// finding's history. The operator may acknowledge, ignore (with a reason) or
// reopen an unresolved finding; see vulntriage.ErrTransition for what is refused.
func (r *VulnerabilityRepository) SetStatus(
	ctx context.Context, id int64, to vulntriage.Status, actor, reason string, at time.Time,
) error {
	switch to {
	case vulntriage.StatusNew, vulntriage.StatusAcknowledged:
	case vulntriage.StatusIgnored:
		if reason == "" {
			return vulntriage.ErrReasonRequired
		}
	case vulntriage.StatusResolved:
		return vulntriage.ErrTransition
	default:
		return fmt.Errorf("%w: unknown status %q", vulntriage.ErrTransition, to)
	}

	return r.db.WithTx(ctx, func(tx *sql.Tx) error {
		var from vulntriage.Status
		err := tx.QueryRowContext(ctx,
			`SELECT status FROM device_vulnerabilities WHERE id = ?`, id).Scan(&from)
		if errors.Is(err, sql.ErrNoRows) {
			return vulntriage.ErrFindingNotFound
		}
		if err != nil {
			return fmt.Errorf("reading finding %d: %w", id, err)
		}
		if from == vulntriage.StatusResolved || from == to {
			return fmt.Errorf("%w: finding %d is %s", vulntriage.ErrTransition, id, from)
		}
		if _, err = tx.ExecContext(ctx,
			`UPDATE device_vulnerabilities SET status = ? WHERE id = ?`, to, id); err != nil {
			return fmt.Errorf("updating finding %d: %w", id, err)
		}
		if _, err = tx.ExecContext(ctx, `
			INSERT INTO vulnerability_status_history
				(vulnerability_id, from_status, to_status, actor, reason, changed_at)
			VALUES (?, ?, ?, ?, ?, ?)
		`, id, from, to, actor, toNullString(reason), at.UTC().Format(time.RFC3339)); err != nil {
			return fmt.Errorf("recording status change of finding %d: %w", id, err)
		}
		return nil
	})
}

// History returns a finding's status changes, oldest first.
func (r *VulnerabilityRepository) History(ctx context.Context, id int64) ([]vulntriage.StatusChange, error) {
	var exists bool
	if err := r.db.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM device_vulnerabilities WHERE id = ?)`, id).Scan(&exists); err != nil {
		return nil, fmt.Errorf("reading finding %d: %w", id, err)
	}
	if !exists {
		return nil, vulntriage.ErrFindingNotFound
	}

	rows, err := r.db.Query(ctx, `
		SELECT from_status, to_status, COALESCE(actor, ''), COALESCE(reason, ''), changed_at
		FROM vulnerability_status_history
		WHERE vulnerability_id = ?
		ORDER BY id
	`, id)
	if err != nil {
		return nil, fmt.Errorf("listing history of finding %d: %w", id, err)
	}
	defer rows.Close()

	out := []vulntriage.StatusChange{}
	for rows.Next() {
		var (
			c       vulntriage.StatusChange
			changed string
		)
		if err = rows.Scan(&c.From, &c.To, &c.Actor, &c.Reason, &changed); err != nil {
			return nil, fmt.Errorf("scanning history of finding %d: %w", id, err)
		}
		if mac, moved := movedTo(c.To, c.Actor, c.Reason); moved {
			c.MovedTo, c.Reason = mac, ""
		}
		if c.ChangedAt, err = time.Parse(time.RFC3339, changed); err != nil {
			return nil, fmt.Errorf("parsing changed_at of finding %d: %w", id, err)
		}
		out = append(out, c)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating history of finding %d: %w", id, err)
	}
	return out, nil
}

// movedTo reads a status change: the MAC address of the record that moveFindings
// moved the finding to. A person cannot resolve a finding, so cannot write one.
func movedTo(to vulntriage.Status, actor, reason string) (string, bool) {
	if to != vulntriage.StatusResolved || actor != "" {
		return "", false
	}
	mac, moved := strings.CutPrefix(reason, movedReason)
	if !moved {
		return "", false
	}
	return mac, true
}
