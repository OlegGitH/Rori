-- +goose Up
CREATE TABLE operations (
 id uuid PRIMARY KEY, tenant_id text NOT NULL, logical_key text NOT NULL, input jsonb NOT NULL, fingerprint text NOT NULL,
 state text NOT NULL CHECK(state IN ('REGISTERED','READY','DISPATCHING','VERIFYING','UNKNOWN','RETRY_SCHEDULED','COMPLETED','CONFIRMED_NOT_APPLIED','DUPLICATE_DETECTED','MANUAL_REVIEW','CANCELLED')),
 attempts integer NOT NULL DEFAULT 0, checks integer NOT NULL DEFAULT 0, allowance integer NOT NULL DEFAULT 0,
 version bigint NOT NULL DEFAULT 1, fence bigint NOT NULL DEFAULT 0, lease_owner text, lease_until timestamptz,
 due_at timestamptz NOT NULL DEFAULT clock_timestamp(), deadline timestamptz NOT NULL, cancel_requested boolean NOT NULL DEFAULT false,recheck_only boolean NOT NULL DEFAULT false,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(), updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(tenant_id,logical_key), UNIQUE(tenant_id,id)
);
CREATE INDEX operations_work ON operations(due_at,lease_until) WHERE state IN ('READY','DISPATCHING','VERIFYING','UNKNOWN','RETRY_SCHEDULED');
CREATE TABLE execution_attempts(id uuid PRIMARY KEY,tenant_id text NOT NULL,operation_id uuid NOT NULL,number integer NOT NULL,state text NOT NULL,fence bigint NOT NULL,started_at timestamptz NOT NULL DEFAULT clock_timestamp(),completed_at timestamptz,provider_request_id text NOT NULL DEFAULT '',transport text NOT NULL DEFAULT '',http_status integer NOT NULL DEFAULT 0,category text NOT NULL DEFAULT '',UNIQUE(operation_id,number),FOREIGN KEY(tenant_id,operation_id) REFERENCES operations(tenant_id,id));
CREATE TABLE outcome_observations(id uuid PRIMARY KEY,tenant_id text NOT NULL,operation_id uuid NOT NULL,evidence jsonb NOT NULL,digest text NOT NULL,verification text NOT NULL,confidence text NOT NULL,collected_at timestamptz NOT NULL DEFAULT clock_timestamp(),FOREIGN KEY(tenant_id,operation_id) REFERENCES operations(tenant_id,id));
CREATE TABLE reconciliation_decisions(id uuid PRIMARY KEY,tenant_id text NOT NULL,operation_id uuid NOT NULL,action text NOT NULL,state text NOT NULL,reason text NOT NULL,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),FOREIGN KEY(tenant_id,operation_id) REFERENCES operations(tenant_id,id));
CREATE TABLE audit_events(sequence bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,tenant_id text NOT NULL,operation_id uuid NOT NULL,type text NOT NULL,actor text NOT NULL,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),data jsonb NOT NULL,FOREIGN KEY(tenant_id,operation_id) REFERENCES operations(tenant_id,id));
CREATE INDEX attempts_operation ON execution_attempts(tenant_id,operation_id,number);
CREATE INDEX observations_operation ON outcome_observations(tenant_id,operation_id,collected_at);
CREATE INDEX decisions_operation ON reconciliation_decisions(tenant_id,operation_id,created_at);
CREATE INDEX audit_operation ON audit_events(tenant_id,operation_id,sequence);
-- +goose StatementBegin
CREATE FUNCTION immutable_audit() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'audit events are append-only'; END $$;
-- +goose StatementEnd
CREATE TRIGGER append_only BEFORE UPDATE OR DELETE ON audit_events FOR EACH ROW EXECUTE FUNCTION immutable_audit();
-- +goose Down
-- Forward-only application migrations. Destructive rollback is intentionally refused.
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'forward-only migration'; END $$;
-- +goose StatementEnd
