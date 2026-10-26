-- +goose Up
ALTER TABLE alien_runtime_workers ADD COLUMN model text NOT NULL DEFAULT '';
ALTER TABLE alien_runtime_workers ADD COLUMN host_ref text NOT NULL DEFAULT '';

CREATE TABLE alien_runtime_task_budgets (
 task_id text PRIMARY KEY, organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 max_chunks integer NOT NULL CHECK(max_chunks BETWEEN 1 AND 20), deadline_at timestamptz NOT NULL,
 mode text NOT NULL CHECK(mode IN ('read-only','workspace-write')), fallback_used boolean NOT NULL DEFAULT false,
 UNIQUE(organization_id,task_id), FOREIGN KEY(organization_id,task_id) REFERENCES alien_tasks(organization_id,id)
);
INSERT INTO alien_runtime_task_budgets(task_id,organization_id,max_chunks,deadline_at,mode)
 SELECT a.task_id,a.organization_id,min(w.max_chunks),min(COALESCE(w.deadline_at,a.started_at+w.hours*interval '1 hour')),
 CASE WHEN bool_and(COALESCE(a.manifest->>'mode'='workspace-write',false)) THEN 'workspace-write' ELSE 'read-only' END
 FROM alien_runtime_attempts a JOIN alien_runtime_workers w ON w.id=a.worker_id GROUP BY a.task_id,a.organization_id;

CREATE TABLE alien_runtime_fallbacks (
 source_worker_id text PRIMARY KEY, organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 target_worker_id text NOT NULL, enabled boolean NOT NULL, on_worker_loss boolean NOT NULL DEFAULT false,
 hours integer NOT NULL CHECK(hours BETWEEN 1 AND 7), expires_at timestamptz NOT NULL,
 max_transfers integer NOT NULL CHECK(max_transfers BETWEEN 1 AND 50), transfers integer NOT NULL DEFAULT 0,
 version integer NOT NULL DEFAULT 1, operation_key text NOT NULL, request_hash text NOT NULL,
 outcome text NOT NULL DEFAULT 'waiting_source', checked_at timestamptz, actor text NOT NULL, updated_at timestamptz NOT NULL DEFAULT now(),
 CHECK(source_worker_id<>target_worker_id), UNIQUE(organization_id,source_worker_id),
 FOREIGN KEY(organization_id,source_worker_id) REFERENCES alien_runtime_workers(organization_id,id),
 FOREIGN KEY(organization_id,target_worker_id) REFERENCES alien_runtime_workers(organization_id,id)
);
-- +goose StatementBegin
DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['alien_runtime_task_budgets','alien_runtime_fallbacks'] LOOP
  EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',t);
  EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',t);
  EXECUTE format('CREATE POLICY organization_isolation ON %I USING(organization_id=jarvis_current_organization()) WITH CHECK(organization_id=jarvis_current_organization())',t);
  IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN EXECUTE format('GRANT SELECT,INSERT,UPDATE ON %I TO jarvis',t); END IF;
 END LOOP;
END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Use a forward fix; retain task budgets and fallback audit history.'; END $$;
-- +goose StatementEnd
