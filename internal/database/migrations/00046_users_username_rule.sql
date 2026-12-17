-- 00046_users_username_rule.sql — every account follows foundation's
-- username rule, credstore.ValidateUsername: 1 to 64 characters without
-- whitespace or control characters (owner decision 2026-12-17). The CHECK
-- moves from 3..64 to 1..64; SQLite counts LENGTH in characters, as the rule
-- counts runes. Whitespace and control characters stay an application check.
--
-- SQLite cannot alter a CHECK, so the table is rebuilt with foreign_keys=OFF
-- for the reason 00010 gives: DROP TABLE users would otherwise cascade into
-- every child table. Every column, constraint and index is carried over as
-- 00045 left them.
--
-- Down restores the 3..64 CHECK and fails while any account has a shorter
-- name: rename those accounts first.
--
-- Regenerate the gate golden after edits:
--   UPDATE_SCHEMA_GOLDEN=1 go test ./internal/database/ -run TestSchemaSnapshot

-- +goose NO TRANSACTION

-- +goose Up
PRAGMA foreign_keys=OFF;
BEGIN;
CREATE TABLE users_new (
				id              INTEGER PRIMARY KEY AUTOINCREMENT,
				username        TEXT    NOT NULL UNIQUE CHECK (LENGTH(username) >= 1 AND LENGTH(username) <= 64),
				password_hash   TEXT    NOT NULL,
				role            TEXT    NOT NULL DEFAULT 'viewer' CHECK (role IN ('admin','operator','viewer')),
				is_active       INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
				last_login      TEXT,
				failed_attempts INTEGER NOT NULL DEFAULT 0,
				locked_until    TEXT,
				token_version   INTEGER NOT NULL DEFAULT 1,
				totp_secret     TEXT,
				totp_enabled    INTEGER NOT NULL DEFAULT 0 CHECK (totp_enabled IN (0,1)),
				auth_provider   TEXT    NOT NULL DEFAULT 'local' CHECK (auth_provider IN ('local','oidc')),
				oidc_issuer     TEXT,
				external_id     TEXT,
				email           TEXT,
				display_name    TEXT,
				client_id       TEXT    NOT NULL DEFAULT 'default' REFERENCES clients(id),
				created_at      TEXT    NOT NULL,
				updated_at      TEXT    NOT NULL,
				CHECK ((oidc_issuer IS NULL) = (external_id IS NULL)),
				CHECK (auth_provider = 'local' OR oidc_issuer IS NOT NULL),
				UNIQUE (oidc_issuer, external_id)
			) STRICT;
INSERT INTO users_new (
				id, username, password_hash, role, is_active, last_login,
				failed_attempts, locked_until, token_version, totp_secret,
				totp_enabled, auth_provider, oidc_issuer, external_id, email,
				display_name, client_id, created_at, updated_at
			)
			SELECT
				id, username, password_hash, role, is_active, last_login,
				failed_attempts, locked_until, token_version, totp_secret,
				totp_enabled, auth_provider, oidc_issuer, external_id, email,
				display_name, client_id, created_at, updated_at
			FROM users;
DROP TABLE users;
ALTER TABLE users_new RENAME TO users;
CREATE INDEX idx_users_active    ON users(is_active);
CREATE INDEX idx_users_email     ON users(email);
CREATE INDEX idx_users_client    ON users(client_id);
CREATE INDEX idx_users_username  ON users(username);
COMMIT;
PRAGMA foreign_keys=ON;

-- +goose Down
PRAGMA foreign_keys=OFF;
BEGIN;
CREATE TABLE users_old (
				id              INTEGER PRIMARY KEY AUTOINCREMENT,
				username        TEXT    NOT NULL UNIQUE CHECK (LENGTH(username) >= 3 AND LENGTH(username) <= 64),
				password_hash   TEXT    NOT NULL,
				role            TEXT    NOT NULL DEFAULT 'viewer' CHECK (role IN ('admin','operator','viewer')),
				is_active       INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0,1)),
				last_login      TEXT,
				failed_attempts INTEGER NOT NULL DEFAULT 0,
				locked_until    TEXT,
				token_version   INTEGER NOT NULL DEFAULT 1,
				totp_secret     TEXT,
				totp_enabled    INTEGER NOT NULL DEFAULT 0 CHECK (totp_enabled IN (0,1)),
				auth_provider   TEXT    NOT NULL DEFAULT 'local' CHECK (auth_provider IN ('local','oidc')),
				oidc_issuer     TEXT,
				external_id     TEXT,
				email           TEXT,
				display_name    TEXT,
				client_id       TEXT    NOT NULL DEFAULT 'default' REFERENCES clients(id),
				created_at      TEXT    NOT NULL,
				updated_at      TEXT    NOT NULL,
				CHECK ((oidc_issuer IS NULL) = (external_id IS NULL)),
				CHECK (auth_provider = 'local' OR oidc_issuer IS NOT NULL),
				UNIQUE (oidc_issuer, external_id)
			) STRICT;
INSERT INTO users_old (
				id, username, password_hash, role, is_active, last_login,
				failed_attempts, locked_until, token_version, totp_secret,
				totp_enabled, auth_provider, oidc_issuer, external_id, email,
				display_name, client_id, created_at, updated_at
			)
			SELECT
				id, username, password_hash, role, is_active, last_login,
				failed_attempts, locked_until, token_version, totp_secret,
				totp_enabled, auth_provider, oidc_issuer, external_id, email,
				display_name, client_id, created_at, updated_at
			FROM users;
DROP TABLE users;
ALTER TABLE users_old RENAME TO users;
CREATE INDEX idx_users_active    ON users(is_active);
CREATE INDEX idx_users_email     ON users(email);
CREATE INDEX idx_users_client    ON users(client_id);
CREATE INDEX idx_users_username  ON users(username);
COMMIT;
PRAGMA foreign_keys=ON;
