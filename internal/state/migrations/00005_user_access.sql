-- +goose Up
ALTER TABLE users
 ADD COLUMN email text,
 ADD COLUMN role text NOT NULL DEFAULT 'viewer' CHECK (role IN ('admin','operator','viewer')),
 ADD COLUMN status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','suspended')),
 ADD COLUMN created_at timestamptz NOT NULL DEFAULT now(),
 ADD COLUMN updated_at timestamptz NOT NULL DEFAULT now();

UPDATE users SET email='owner@local', role='admin' WHERE id='owner';
ALTER TABLE users ALTER COLUMN email SET NOT NULL;
CREATE UNIQUE INDEX users_email_unique ON users(lower(email));

CREATE TABLE user_tokens (
 id text PRIMARY KEY,
 user_id text NOT NULL REFERENCES users,
 name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 128),
 token_hash bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
 expires_at timestamptz,
 last_used_at timestamptz,
 revoked_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX user_tokens_active ON user_tokens(user_id, created_at DESC) WHERE revoked_at IS NULL;

-- +goose Down
DROP TABLE user_tokens;
DROP INDEX users_email_unique;
ALTER TABLE users DROP COLUMN email, DROP COLUMN role, DROP COLUMN status, DROP COLUMN created_at, DROP COLUMN updated_at;
