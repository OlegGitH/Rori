-- +goose Up
ALTER TABLE devices DROP CONSTRAINT devices_status_check;
ALTER TABLE devices ADD CONSTRAINT devices_status_check CHECK (status IN ('pending','active','suspended','revoked'));

CREATE TABLE device_enrollments (
 id text PRIMARY KEY,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('ENR', number)) STORED UNIQUE,
 created_by text NOT NULL REFERENCES users,
 name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 128),
 capabilities jsonb NOT NULL CHECK (jsonb_typeof(capabilities) = 'array'),
 workspace text NOT NULL CHECK (length(workspace) BETWEEN 1 AND 4096),
 server_url text NOT NULL CHECK (length(server_url) BETWEEN 8 AND 2048),
 temporal_address text NOT NULL CHECK (length(temporal_address) BETWEEN 3 AND 512),
 temporal_namespace text NOT NULL CHECK (length(temporal_namespace) BETWEEN 1 AND 128),
 token_hash bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
 status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','consumed','revoked','expired')),
 expires_at timestamptz NOT NULL,
 consumed_at timestamptz,
 device_id text UNIQUE REFERENCES devices,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX device_enrollments_status_expiry ON device_enrollments(status, expires_at);

-- +goose Down
DROP TABLE device_enrollments;
ALTER TABLE devices DROP CONSTRAINT devices_status_check;
ALTER TABLE devices ADD CONSTRAINT devices_status_check CHECK (status IN ('active','suspended','revoked'));
