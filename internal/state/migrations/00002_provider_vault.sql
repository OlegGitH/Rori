-- +goose Up
CREATE TABLE provider_credentials (
 id text PRIMARY KEY,
 provider text NOT NULL CHECK (provider ~ '^[a-z0-9][a-z0-9._-]{1,63}$'),
 label text NOT NULL CHECK (length(btrim(label)) BETWEEN 1 AND 128),
 base_url text NOT NULL DEFAULT '',
 ciphertext bytea,
 nonce bytea,
 key_version integer NOT NULL DEFAULT 1 CHECK (key_version > 0),
 last_four text NOT NULL CHECK (length(last_four) = 4),
 status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','revoked')),
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 last_used_at timestamptz
);
CREATE UNIQUE INDEX one_active_provider_label ON provider_credentials(provider,label) WHERE status='active';

-- +goose Down
DROP TABLE provider_credentials;
