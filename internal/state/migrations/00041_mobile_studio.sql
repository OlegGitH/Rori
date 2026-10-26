-- +goose Up
CREATE TABLE mobile_ideas (
 id text PRIMARY KEY, number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS ('MOB-'||lpad(number::text,6,'0')) STORED UNIQUE,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 project_id text NOT NULL, title text NOT NULL, content jsonb NOT NULL,
 status text NOT NULL DEFAULT 'idea' CHECK(status IN ('idea','approved','rejected')),
 accepted_scan_id text, accepted_hash text, decided_by text REFERENCES users, decided_at timestamptz,
 implementation_task_id text, operation_key text NOT NULL, request_hash text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,id),UNIQUE(organization_id,project_id,operation_key),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id),
 FOREIGN KEY(organization_id,implementation_task_id) REFERENCES alien_tasks(organization_id,id)
);
ALTER TABLE alien_entries ADD UNIQUE(organization_id,id);
CREATE TABLE mobile_scans (
 id text PRIMARY KEY, number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS ('MSC-'||lpad(number::text,6,'0')) STORED UNIQUE,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 project_id text NOT NULL, worker_id text NOT NULL, task_id text NOT NULL,
 snapshot jsonb NOT NULL, snapshot_hash text NOT NULL,
 status text NOT NULL DEFAULT 'queued' CHECK(status IN ('queued','proposed','invalid','canceled')),
 report_id text, result jsonb, error text NOT NULL DEFAULT '',
 operation_key text NOT NULL, request_hash text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), completed_at timestamptz,
 UNIQUE(organization_id,id),UNIQUE(organization_id,project_id,operation_key),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id),
 FOREIGN KEY(organization_id,worker_id) REFERENCES alien_runtime_workers(organization_id,id),
 FOREIGN KEY(organization_id,task_id) REFERENCES alien_tasks(organization_id,id),
 FOREIGN KEY(organization_id,report_id) REFERENCES alien_entries(organization_id,id)
);
CREATE UNIQUE INDEX mobile_one_active_scan ON mobile_scans(organization_id,project_id) WHERE status='queued';
ALTER TABLE mobile_ideas ADD FOREIGN KEY(organization_id,accepted_scan_id) REFERENCES mobile_scans(organization_id,id);
-- +goose StatementBegin
DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['mobile_ideas','mobile_scans'] LOOP
  EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',t);
  EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',t);
  EXECUTE format('CREATE POLICY organization_isolation ON %I USING(organization_id=jarvis_current_organization()) WITH CHECK(organization_id=jarvis_current_organization())',t);
  IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN
   EXECUTE format('GRANT SELECT,INSERT,UPDATE ON %I TO jarvis',t);
   EXECUTE format('GRANT USAGE,SELECT ON SEQUENCE %I TO jarvis',t||'_number_seq');
  END IF;
 END LOOP;
END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Use a forward fix; retain mobile ideas, proposals and approval history.'; END $$;
-- +goose StatementEnd
