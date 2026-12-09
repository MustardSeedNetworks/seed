-- 00042_device_image_stagings.sql — the image Seed last staged on each target
-- (P-D3, #3499, ADR-0035 §3).
--
-- One row per target, written when a staging job sets the boot image and
-- removed when a new staging starts or a reload is sent. Junos names no
-- pending software, so a Junos reload is refused unless this row names the
-- image and the release the device still runs. The row goes with its target
-- or its image.
--
-- Regenerate the gate golden after edits:
--   UPDATE_SCHEMA_GOLDEN=1 go test ./internal/database/ -run TestSchemaSnapshot

-- +goose Up
CREATE TABLE device_image_stagings (
				client_id       TEXT NOT NULL,
				target_id       TEXT NOT NULL,
				image_id        TEXT NOT NULL REFERENCES device_images(id) ON DELETE CASCADE,
				running_version TEXT NOT NULL,
				staged_at       TEXT NOT NULL,
				PRIMARY KEY (client_id, target_id),
				FOREIGN KEY (client_id, target_id)
					REFERENCES device_config_targets(client_id, id) ON DELETE CASCADE
			) STRICT;
CREATE INDEX idx_device_image_stagings_image ON device_image_stagings(image_id);

-- +goose Down
DROP TABLE device_image_stagings;
