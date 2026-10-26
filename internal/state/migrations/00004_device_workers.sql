-- +goose Up
CREATE TABLE devices (
 id text PRIMARY KEY,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('DEV', number)) STORED UNIQUE,
 owner_id text NOT NULL DEFAULT 'owner' REFERENCES users,
 name text NOT NULL CHECK (length(btrim(name)) > 0),
 hostname text NOT NULL,
 platform text NOT NULL,
 version text NOT NULL,
 status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','suspended','revoked')),
 capabilities jsonb NOT NULL CHECK (jsonb_typeof(capabilities) = 'array'),
 public_key bytea NOT NULL UNIQUE CHECK (octet_length(public_key) = 32),
 key_fingerprint text NOT NULL UNIQUE,
 task_queue text NOT NULL UNIQUE,
 last_seen_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE device_auth_nonces (
 device_id text NOT NULL REFERENCES devices,
 nonce text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(device_id, nonce)
);

CREATE TABLE device_jobs (
 id text PRIMARY KEY,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('DJB', number)) STORED UNIQUE,
 device_id text NOT NULL REFERENCES devices,
 project_id text REFERENCES projects,
 objective_id text REFERENCES objectives,
 action text NOT NULL,
 required_capability text NOT NULL,
 input jsonb NOT NULL DEFAULT '{}',
 output jsonb,
 status text NOT NULL CHECK(status IN ('queued','dispatched','running','cancel_requested','completed','failed','canceled')),
 error text NOT NULL DEFAULT '',
 timeout_seconds integer NOT NULL CHECK(timeout_seconds BETWEEN 1 AND 3600),
 idempotency_key text NOT NULL UNIQUE,
 request_hash text NOT NULL,
 workflow_id text NOT NULL UNIQUE,
 started_at timestamptz,
 finished_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE device_receipts (
 id text PRIMARY KEY,
 job_id text NOT NULL UNIQUE REFERENCES device_jobs,
 device_id text NOT NULL REFERENCES devices,
 payload jsonb NOT NULL,
 payload_hash text NOT NULL,
 signature text NOT NULL,
 key_fingerprint text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE device_outbox (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 job_id text NOT NULL REFERENCES device_jobs,
 command text NOT NULL CHECK(command IN ('start','cancel')),
 delivered_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(job_id, command)
);

CREATE INDEX devices_status_seen ON devices(status, last_seen_at DESC);
CREATE INDEX device_jobs_device_created ON device_jobs(device_id, created_at DESC);
CREATE INDEX device_jobs_project_created ON device_jobs(project_id, created_at DESC);
CREATE INDEX device_outbox_pending ON device_outbox(id) WHERE delivered_at IS NULL;
CREATE INDEX device_auth_nonces_created ON device_auth_nonces(created_at);

-- +goose Down
DROP TABLE device_outbox, device_receipts, device_jobs, device_auth_nonces, devices;
