-- +goose Up
CREATE TABLE identity_webhook_events (
 id text PRIMARY KEY,
 event_type text NOT NULL,
 occurred_at timestamptz NOT NULL,
 payload_hash text NOT NULL,
 processed_at timestamptz NOT NULL DEFAULT now()
);
REVOKE UPDATE,DELETE,TRUNCATE ON identity_webhook_events FROM PUBLIC;

-- +goose Down
DROP TABLE identity_webhook_events;
