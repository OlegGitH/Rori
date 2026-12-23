-- +goose Up
-- A project's outbound notification channels. Each channel has its own event
-- cursor, so a new channel never replays history, and its own back-off, so one
-- broken destination never delays another. Secrets (a Telegram bot token, an
-- API credential, a webhook signing key) are stored only as vault ciphertext.
CREATE TABLE project_notification_channels (
 id text PRIMARY KEY,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('NCH', number)) STORED UNIQUE,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 project_id text NOT NULL,
 kind text NOT NULL CHECK(kind IN ('email','telegram','webhook','api_call')),
 name text NOT NULL CHECK(length(btrim(name)) BETWEEN 1 AND 120),
 config jsonb NOT NULL CHECK(jsonb_typeof(config)='object' AND pg_column_size(config)<=4096),
 secret_ciphertext bytea NOT NULL DEFAULT ''::bytea,
 secret_nonce bytea NOT NULL DEFAULT ''::bytea,
 categories text[] NOT NULL CHECK(cardinality(categories) BETWEEN 1 AND 5 AND categories <@ ARRAY['tasks','providers','approvals','security','attention']::text[]),
 status text NOT NULL DEFAULT 'active' CHECK(status IN ('active','paused')),
 min_interval_seconds integer NOT NULL DEFAULT 60 CHECK(min_interval_seconds BETWEEN 0 AND 86400),
 cursor_event_id bigint NOT NULL DEFAULT 0,
 next_attempt_at timestamptz,
 consecutive_failures integer NOT NULL DEFAULT 0,
 last_delivery_at timestamptz,
 last_status text NOT NULL DEFAULT '',
 created_by text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,id),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id)
);
CREATE INDEX project_notification_channels_project ON project_notification_channels(organization_id,project_id,created_at);
CREATE INDEX project_notification_channels_due ON project_notification_channels(organization_id,next_attempt_at) WHERE status='active';

ALTER TABLE project_notification_channels ENABLE ROW LEVEL SECURITY;
ALTER TABLE project_notification_channels FORCE ROW LEVEL SECURITY;
CREATE POLICY organization_isolation ON project_notification_channels USING(organization_id=jarvis_current_organization()) WITH CHECK(organization_id=jarvis_current_organization());
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN
  GRANT SELECT,INSERT,UPDATE,DELETE ON project_notification_channels TO jarvis;
  GRANT USAGE,SELECT ON SEQUENCE project_notification_channels_number_seq TO jarvis;
 END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Notification channels are forward only; apply a forward fix.'; END $$;
-- +goose StatementEnd
