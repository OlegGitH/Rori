-- +goose Up
CREATE TABLE alien_runtime_workers (
 id text PRIMARY KEY, organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 agent_id text NOT NULL, credential_id text NOT NULL, runtime text NOT NULL CHECK(runtime IN ('codex','claude','gemini')),
 version text NOT NULL, account_ref text NOT NULL, workspace_ref text NOT NULL,
 requested_mode text NOT NULL CHECK(requested_mode IN ('read-only','workspace-write')),
 allowed_mode text NOT NULL DEFAULT 'read-only' CHECK(allowed_mode IN ('read-only','workspace-write')),
 hours integer NOT NULL CHECK(hours BETWEEN 1 AND 7), max_tasks integer NOT NULL CHECK(max_tasks BETWEEN 1 AND 50),
 max_chunks integer NOT NULL CHECK(max_chunks BETWEEN 1 AND 20), chunk_minutes integer NOT NULL CHECK(chunk_minutes BETWEEN 1 AND 60),
 desired_state text NOT NULL DEFAULT 'paused' CHECK(desired_state IN ('running','paused','stopped')),
 observed_state text NOT NULL DEFAULT 'ready', waiting_reason text NOT NULL DEFAULT '',
 instance_hash bytea NOT NULL, instance_until timestamptz NOT NULL,
 policy_version integer NOT NULL DEFAULT 1, retry_version integer NOT NULL DEFAULT 0,
 last_seen timestamptz NOT NULL DEFAULT now(), started_at timestamptz, deadline_at timestamptz,
 current_task_id text, current_attempt_id text, quota_until timestamptz, quota_blocked boolean NOT NULL DEFAULT false,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,id),
 FOREIGN KEY(organization_id,agent_id) REFERENCES alien_agents(organization_id,id),
 FOREIGN KEY(organization_id,credential_id) REFERENCES alien_tokens(organization_id,id),
 FOREIGN KEY(organization_id,current_task_id) REFERENCES alien_tasks(organization_id,id)
);
CREATE TABLE alien_runtime_attempts (
 id text PRIMARY KEY, organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 worker_id text NOT NULL, task_id text NOT NULL, operation_key text NOT NULL,
 status text NOT NULL DEFAULT 'running' CHECK(status IN ('running','completed','checkpoint','blocked','quota','interrupted')),
 manifest jsonb NOT NULL DEFAULT '{}', started_at timestamptz NOT NULL DEFAULT now(), finished_at timestamptz,
 UNIQUE(organization_id,id), UNIQUE(organization_id,worker_id,operation_key),
 FOREIGN KEY(organization_id,worker_id) REFERENCES alien_runtime_workers(organization_id,id),
 FOREIGN KEY(organization_id,task_id) REFERENCES alien_tasks(organization_id,id)
);
ALTER TABLE alien_runtime_workers ADD FOREIGN KEY(organization_id,current_attempt_id) REFERENCES alien_runtime_attempts(organization_id,id);
CREATE INDEX alien_runtime_account ON alien_runtime_workers(organization_id,runtime,account_ref);
CREATE INDEX alien_runtime_workspace ON alien_runtime_workers(organization_id,workspace_ref);
CREATE INDEX alien_runtime_task_attempts ON alien_runtime_attempts(organization_id,task_id,started_at);
-- +goose StatementBegin
DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['alien_runtime_workers','alien_runtime_attempts'] LOOP
  EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',t);
  EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',t);
  EXECUTE format('CREATE POLICY organization_isolation ON %I USING(organization_id=jarvis_current_organization()) WITH CHECK(organization_id=jarvis_current_organization())',t);
  IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN EXECUTE format('GRANT SELECT,INSERT,UPDATE ON %I TO jarvis',t);END IF;
 END LOOP;
END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Use a forward fix; preserve runtime attempts, context and review history.';END $$;
-- +goose StatementEnd
