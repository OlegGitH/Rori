-- +goose Up
ALTER TABLE provider_credentials
  ADD COLUMN workspace_id text NOT NULL DEFAULT '',
  ADD COLUMN last_tested_at timestamptz,
  ADD COLUMN last_test_status text,
  ADD COLUMN last_test_model text NOT NULL DEFAULT '',
  ADD COLUMN last_test_latency_ms bigint;

ALTER TABLE provider_credentials ADD CONSTRAINT provider_workspace_id_format CHECK (
  workspace_id = '' OR workspace_id ~ '^wrkspc_[A-Za-z0-9]+$'
);
ALTER TABLE provider_credentials ADD CONSTRAINT provider_test_status_valid CHECK (
  last_test_status IS NULL OR last_test_status IN ('connected','failed')
);

-- +goose Down
ALTER TABLE provider_credentials DROP CONSTRAINT provider_test_status_valid;
ALTER TABLE provider_credentials DROP CONSTRAINT provider_workspace_id_format;
ALTER TABLE provider_credentials
  DROP COLUMN last_test_latency_ms,
  DROP COLUMN last_test_model,
  DROP COLUMN last_test_status,
  DROP COLUMN last_tested_at,
  DROP COLUMN workspace_id;
