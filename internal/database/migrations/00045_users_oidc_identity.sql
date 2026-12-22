-- 00045_users_oidc_identity.sql — single sign-on moves from the fixed
-- google/microsoft/github providers to OpenID Connect (msn-owner-decisions §33).
--
-- An identity is now (oidc_issuer, external_id): the issuer URL and the
-- token's subject. A row with auth_provider 'oidc' was created at sign-in
-- from the operator's group-to-role map and has no password. A 'local' row
-- may also carry an identity, linked by an administrator; it keeps its own
-- role and its password sign-in.
--
-- Rows from the old providers have no issuer to carry over. They are deleted,
-- and so are their API tokens, passkeys and dashboards: by name, because no ON
-- DELETE CASCADE fires here. The users they belonged to sign in again
-- through a configured provider, or an administrator links them.
--
-- The rebuild itself runs with foreign_keys=OFF for the reason 00010 gives:
-- DROP TABLE users would otherwise cascade into every child table.
--
-- Regenerate the gate golden after edits:
--   UPDATE_SCHEMA_GOLDEN=1 go test ./internal/database/ -run TestSchemaSnapshot

-- +goose Up
DELETE FROM api_tokens WHERE owner_username IN (SELECT username FROM users WHERE auth_provider <> 'local');
DELETE FROM webauthn_credentials WHERE user_id IN (SELECT id FROM users WHERE auth_provider <> 'local');
DELETE FROM user_dashboards WHERE user_id IN (SELECT id FROM users WHERE auth_provider <> 'local');
DELETE FROM users WHERE auth_provider <> 'local';
CREATE TABLE users_new (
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
INSERT INTO users_new (
				id, username, password_hash, role, is_active, last_login,
				failed_attempts, locked_until, token_version, totp_secret,
				totp_enabled, auth_provider, email, display_name, client_id,
				created_at, updated_at
			)
			SELECT
				id, username, password_hash, role, is_active, last_login,
				failed_attempts, locked_until, token_version, totp_secret,
				totp_enabled, auth_provider, email, display_name, client_id,
				created_at, updated_at
			FROM users;
DROP TABLE users;
ALTER TABLE users_new RENAME TO users;
CREATE INDEX idx_users_active    ON users(is_active);
CREATE INDEX idx_users_email     ON users(email);
CREATE INDEX idx_users_client    ON users(client_id);
CREATE INDEX idx_users_username  ON users(username);

-- +goose Down
DELETE FROM api_tokens WHERE owner_username IN (SELECT username FROM users WHERE auth_provider <> 'local');
DELETE FROM webauthn_credentials WHERE user_id IN (SELECT id FROM users WHERE auth_provider <> 'local');
DELETE FROM user_dashboards WHERE user_id IN (SELECT id FROM users WHERE auth_provider <> 'local');
DELETE FROM users WHERE auth_provider <> 'local';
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
				auth_provider   TEXT    NOT NULL DEFAULT 'local' CHECK (auth_provider IN ('local','google','microsoft','github')),
				external_id     TEXT,
				email           TEXT,
				display_name    TEXT,
				client_id       TEXT    NOT NULL DEFAULT 'default' REFERENCES clients(id),
				created_at      TEXT    NOT NULL,
				updated_at      TEXT    NOT NULL,
				UNIQUE (auth_provider, external_id)
			) STRICT;
INSERT INTO users_old (
				id, username, password_hash, role, is_active, last_login,
				failed_attempts, locked_until, token_version, totp_secret,
				totp_enabled, auth_provider, email, display_name, client_id,
				created_at, updated_at
			)
			SELECT
				id, username, password_hash, role, is_active, last_login,
				failed_attempts, locked_until, token_version, totp_secret,
				totp_enabled, auth_provider, email, display_name, client_id,
				created_at, updated_at
			FROM users;
DROP TABLE users;
ALTER TABLE users_old RENAME TO users;
CREATE INDEX idx_users_active               ON users(is_active);
CREATE INDEX idx_users_email                ON users(email);
CREATE INDEX idx_users_provider_external_id ON users(auth_provider, external_id);
CREATE INDEX idx_users_client               ON users(client_id);
CREATE INDEX idx_users_username             ON users(username);
