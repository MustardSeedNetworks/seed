package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/polling/observation"
)

// SNMPObservationsRepository owns CRUD over snmp_observations.
type SNMPObservationsRepository struct {
	db *DB
}

// Insert records one observation. ObservedAt and IngestedAt are
// stamped if zero.
func (r *SNMPObservationsRepository) Insert(ctx context.Context, obs *observation.SNMPObservation) error {
	if obs.Kind == "" {
		return errors.New("snmp_observations: Kind required")
	}
	if obs.TargetID == "" {
		return errors.New("snmp_observations: TargetID required")
	}
	now := time.Now().UTC()
	if obs.ObservedAt.IsZero() {
		obs.ObservedAt = now
	}
	if obs.IngestedAt.IsZero() {
		obs.IngestedAt = now
	}
	if obs.ClientID == "" {
		obs.ClientID = "default"
	}

	res, err := r.db.Exec(ctx, `
		INSERT INTO snmp_observations (client_id, target_id, kind, observed_at, payload_json, ingested_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`,
		obs.ClientID,
		obs.TargetID,
		obs.Kind,
		obs.ObservedAt.UTC().Format(time.RFC3339Nano),
		obs.PayloadJSON,
		obs.IngestedAt.UTC().Format(time.RFC3339Nano),
	)
	if err != nil {
		return fmt.Errorf("insert snmp_observation: %w", err)
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		obs.ID = id
	}
	return nil
}

// errUnboundedList refuses the zero ListOptions, which has no lower bound.
var errUnboundedList = errors.New("list snmp_observations: no lower bound; build the options with observation.Since")

// List returns the observations opts selects, newest first. Limit defaults to
// 100; clamped to 1000. The bound keeps the scan to the observed_at range
// it names (D-SEED-169).
func (r *SNMPObservationsRepository) List(
	ctx context.Context,
	opts observation.ListOptions,
) ([]*observation.SNMPObservation, error) {
	const defaultLimit, maxLimit = 100, 1000
	if opts.Bound().IsZero() {
		return nil, errUnboundedList
	}

	query, args := newListQueryBuilder(`
		SELECT id, client_id, target_id, kind, observed_at, payload_json, ingested_at
		FROM snmp_observations
		WHERE 1=1
	`).
		Where("AND kind = ?", opts.Kind()).
		WhereTime("AND observed_at >= ?", opts.Bound()).
		OrderLimit("ORDER BY observed_at DESC", opts.Limit(), defaultLimit, maxLimit).
		Build()

	return queryRows(ctx, r.db, query, args, scanSNMPObservation, "list snmp_observations")
}

// LatestPerTarget returns each polling target's most recent observation of
// kind, across every client; a target with none contributes nothing. Each
// target is one seek on idx_snmp_observations_latest, so the cost follows the
// number of targets, not the table's size.
func (r *SNMPObservationsRepository) LatestPerTarget(
	ctx context.Context,
	kind string,
) ([]*observation.SNMPObservation, error) {
	return queryRows(ctx, r.db, `
		SELECT o.id, o.client_id, o.target_id, o.kind, o.observed_at, o.payload_json, o.ingested_at
		FROM polling_targets pt
		JOIN snmp_observations o ON o.id = (
			SELECT latest.id FROM snmp_observations latest
			WHERE latest.client_id = pt.client_id AND latest.target_id = pt.id AND latest.kind = ?
			ORDER BY latest.observed_at DESC, latest.id DESC LIMIT 1
		)
	`, []any{kind}, scanSNMPObservation, "latest snmp_observations per target")
}

// observationPurgeBatch caps one purge statement. A whole backlog in one
// statement held the single writer for 32 s on a 2.1-million-row table
// (D-SEED-160), stalling every collector's insert; batches let them in.
const observationPurgeBatch = 50_000

// DeleteOlderThan removes observations whose observed_at is before
// cutoff, in batches. Returns the number of rows deleted.
func (r *SNMPObservationsRepository) DeleteOlderThan(ctx context.Context, cutoff time.Time) (int64, error) {
	var total int64
	for {
		res, err := r.db.Exec(ctx, `
			DELETE FROM snmp_observations WHERE id IN (
				SELECT id FROM snmp_observations WHERE observed_at < ? LIMIT ?
			)`,
			cutoff.UTC().Format(time.RFC3339Nano), observationPurgeBatch,
		)
		if err != nil {
			return total, fmt.Errorf("purge snmp_observations: %w", err)
		}
		if res == nil {
			return total, errors.New("purge snmp_observations: nil sql.Result")
		}
		n, _ := res.RowsAffected()
		total += n
		if n < observationPurgeBatch {
			return total, nil
		}
	}
}

// scanSNMPObservation reads a row via a [sql.Row.Scan] or
// [sql.Rows.Scan] signature.
func scanSNMPObservation(scan func(...any) error) (*observation.SNMPObservation, error) {
	var (
		obs           observation.SNMPObservation
		observedAtStr string
		ingestedAtStr string
	)
	err := scan(
		&obs.ID, &obs.ClientID, &obs.TargetID, &obs.Kind,
		&observedAtStr, &obs.PayloadJSON, &ingestedAtStr,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, fmt.Errorf("scan snmp_observation: %w", err)
	}
	if parsed, perr := time.Parse(time.RFC3339Nano, observedAtStr); perr == nil {
		obs.ObservedAt = parsed
	}
	if parsed, perr := time.Parse(time.RFC3339Nano, ingestedAtStr); perr == nil {
		obs.IngestedAt = parsed
	}
	return &obs, nil
}
