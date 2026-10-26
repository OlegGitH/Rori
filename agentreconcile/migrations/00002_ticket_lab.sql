-- +goose Up
CREATE SCHEMA ticketlab;
CREATE TABLE ticketlab.entities(id uuid PRIMARY KEY,provider text NOT NULL,external_reference uuid NOT NULL,fingerprint text NOT NULL,payload jsonb NOT NULL,native_key uuid,visible_at timestamptz NOT NULL DEFAULT clock_timestamp(),created_at timestamptz NOT NULL DEFAULT clock_timestamp());
CREATE UNIQUE INDEX ticket_native_key ON ticketlab.entities(provider,native_key) WHERE native_key IS NOT NULL;
CREATE INDEX ticket_reference ON ticketlab.entities(provider,external_reference);
CREATE TABLE ticketlab.requests(attempt_id uuid PRIMARY KEY,provider text NOT NULL,external_reference uuid NOT NULL,not_applied boolean NOT NULL);
CREATE TABLE ticketlab.faults(provider text NOT NULL,correlation_id text NOT NULL,mode text NOT NULL,remaining integer NOT NULL,delay_ms integer NOT NULL DEFAULT 0,PRIMARY KEY(provider,correlation_id));
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'forward-only migration'; END $$;
-- +goose StatementEnd
