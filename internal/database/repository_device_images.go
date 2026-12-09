package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/deviceconfig"
)

// InsertImage stores an image record, generating its id. A name the client
// already has is deviceconfig.ErrImageExists.
func (r *DeviceConfigRepository) InsertImage(ctx context.Context, img *deviceconfig.Image) error {
	img.ID = "dim-" + randomID()
	_, err := r.db.Exec(ctx, `INSERT INTO device_images (id, client_id, name, platform, size, sha256, sha512,
			uploaded_by, uploaded_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		img.ID, img.ClientID, img.Name, string(img.Platform), img.Size, img.SHA256, img.SHA512,
		img.UploadedBy, img.UploadedAt.UTC().Format(time.RFC3339))
	if isUniqueConstraintError(err) {
		return deviceconfig.ErrImageExists
	}
	if err != nil {
		return fmt.Errorf("insert device_images: %w", err)
	}
	return nil
}

const deviceImageColumns = `id, client_id, name, platform, size, sha256, sha512, uploaded_by, uploaded_at`

func scanDeviceImage(row interface{ Scan(...any) error }) (deviceconfig.Image, error) {
	var (
		img                  deviceconfig.Image
		platform, uploadedAt string
	)
	if err := row.Scan(&img.ID, &img.ClientID, &img.Name, &platform, &img.Size, &img.SHA256, &img.SHA512,
		&img.UploadedBy, &uploadedAt); err != nil {
		return deviceconfig.Image{}, err
	}
	img.Platform = deviceconfig.Platform(platform)
	img.UploadedAt = parseBackupTime(uploadedAt)
	return img, nil
}

// ListImages returns the client's images, newest first.
func (r *DeviceConfigRepository) ListImages(ctx context.Context, clientID string) ([]deviceconfig.Image, error) {
	rows, err := r.db.Query(ctx, `SELECT `+deviceImageColumns+`
		FROM device_images WHERE client_id = ? ORDER BY uploaded_at DESC, id`, clientID)
	if err != nil {
		return nil, fmt.Errorf("list device_images: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []deviceconfig.Image
	for rows.Next() {
		img, scanErr := scanDeviceImage(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scan device_images: %w", scanErr)
		}
		out = append(out, img)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate device_images: %w", err)
	}
	return out, nil
}

// GetImage returns one image record of the client.
func (r *DeviceConfigRepository) GetImage(ctx context.Context, clientID, id string) (deviceconfig.Image, error) {
	img, err := scanDeviceImage(r.db.QueryRow(ctx, `SELECT `+deviceImageColumns+`
		FROM device_images WHERE id = ? AND client_id = ?`, id, clientID))
	if errors.Is(err, sql.ErrNoRows) {
		return deviceconfig.Image{}, deviceconfig.ErrNotFound
	}
	if err != nil {
		return deviceconfig.Image{}, fmt.Errorf("get device_images: %w", err)
	}
	return img, nil
}

// DeleteImage removes an image record.
func (r *DeviceConfigRepository) DeleteImage(ctx context.Context, clientID, id string) error {
	res, err := r.db.Exec(ctx, `DELETE FROM device_images WHERE id = ? AND client_id = ?`, id, clientID)
	if err != nil {
		return fmt.Errorf("delete device_images: %w", err)
	}
	return requireOneRow(res)
}

// RecordStaging stores the image last staged on a target, replacing the
// target's previous record.
func (r *DeviceConfigRepository) RecordStaging(ctx context.Context, s deviceconfig.Staging) error {
	_, err := r.db.Exec(ctx, `INSERT INTO device_image_stagings
			(client_id, target_id, image_id, running_version, staged_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (client_id, target_id) DO UPDATE SET
			image_id = excluded.image_id, running_version = excluded.running_version,
			staged_at = excluded.staged_at`,
		s.ClientID, s.TargetID, s.ImageID, s.RunningVersion, s.StagedAt.UTC().Format(time.RFC3339))
	if err != nil {
		return fmt.Errorf("record device_image_stagings: %w", err)
	}
	return nil
}

// GetStaging returns the image last staged on a target.
func (r *DeviceConfigRepository) GetStaging(
	ctx context.Context, clientID, targetID string,
) (deviceconfig.Staging, error) {
	s := deviceconfig.Staging{ClientID: clientID, TargetID: targetID}
	var stagedAt string
	err := r.db.QueryRow(ctx, `SELECT image_id, running_version, staged_at
		FROM device_image_stagings WHERE client_id = ? AND target_id = ?`, clientID, targetID).
		Scan(&s.ImageID, &s.RunningVersion, &stagedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return deviceconfig.Staging{}, deviceconfig.ErrNotFound
	}
	if err != nil {
		return deviceconfig.Staging{}, fmt.Errorf("get device_image_stagings: %w", err)
	}
	s.StagedAt = parseBackupTime(stagedAt)
	return s, nil
}

// ClearStaging removes a target's staging record, if it has one.
func (r *DeviceConfigRepository) ClearStaging(ctx context.Context, clientID, targetID string) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM device_image_stagings WHERE client_id = ? AND target_id = ?`,
		clientID, targetID); err != nil {
		return fmt.Errorf("clear device_image_stagings: %w", err)
	}
	return nil
}
