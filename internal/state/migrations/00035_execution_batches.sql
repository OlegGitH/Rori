-- +goose Up
CREATE TABLE execution_batches (
 id text PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 title text NOT NULL CHECK(length(title) BETWEEN 1 AND 160),
 mode text NOT NULL CHECK(mode IN ('chunk','window')),
 hours integer NOT NULL CHECK(hours BETWEEN 0 AND 7),
 concurrency integer NOT NULL CHECK(concurrency BETWEEN 1 AND 3),
 failures_seen integer NOT NULL DEFAULT 0,
 pause_on_failure boolean NOT NULL DEFAULT true,
 status text NOT NULL DEFAULT 'paused' CHECK(status IN ('paused','running','stopped','completed','expired')),
 created_by text NOT NULL REFERENCES users,
 operation_key text NOT NULL,
 request_hash text NOT NULL,
 started_at timestamptz,
 deadline_at timestamptz,
 last_error text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,id), UNIQUE(organization_id,operation_key),
 CHECK((mode='chunk' AND hours=0) OR (mode='window' AND hours BETWEEN 1 AND 7))
);
CREATE TABLE execution_batch_items (
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 batch_id text NOT NULL,
 position integer NOT NULL CHECK(position BETWEEN 1 AND 50),
 work_id text NOT NULL,
 run_id text,
 PRIMARY KEY(organization_id,batch_id,position),
 FOREIGN KEY(organization_id,batch_id) REFERENCES execution_batches(organization_id,id),
 FOREIGN KEY(organization_id,work_id) REFERENCES work_items(organization_id,id),
 FOREIGN KEY(organization_id,run_id) REFERENCES runs(organization_id,id)
);
ALTER TABLE execution_batches ENABLE ROW LEVEL SECURITY;
ALTER TABLE execution_batches FORCE ROW LEVEL SECURITY;
CREATE POLICY organization_isolation ON execution_batches USING(organization_id=jarvis_current_organization()) WITH CHECK(organization_id=jarvis_current_organization());
ALTER TABLE execution_batch_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE execution_batch_items FORCE ROW LEVEL SECURITY;
CREATE POLICY organization_isolation ON execution_batch_items USING(organization_id=jarvis_current_organization()) WITH CHECK(organization_id=jarvis_current_organization());
CREATE INDEX execution_batches_pending ON execution_batches(organization_id,status,created_at);
-- +goose StatementBegin
DO $$ BEGIN IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN GRANT SELECT,INSERT,UPDATE ON execution_batches,execution_batch_items TO jarvis; END IF; END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Use a forward migration; preserve execution policy and run history.'; END $$;
-- +goose StatementEnd
