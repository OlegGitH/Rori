-- +goose Up
CREATE TABLE project_scan_agents (
 id text PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 name text NOT NULL CHECK(length(btrim(name)) BETWEEN 1 AND 120),
 kind text NOT NULL CHECK(kind IN ('tasks','spend','security')),
 enabled boolean NOT NULL DEFAULT false,
 interval_minutes integer NOT NULL CHECK(interval_minutes BETWEEN 5 AND 10080),
 lookback_hours integer NOT NULL CHECK(lookback_hours BETWEEN 1 AND 720),
 stale_hours integer NOT NULL CHECK(stale_hours BETWEEN 1 AND 168),
 cost_threshold_usd numeric NOT NULL CHECK(cost_threshold_usd > 0 AND cost_threshold_usd <= 100000),
 next_scan_at timestamptz NOT NULL DEFAULT now(),
 requested_at timestamptz,
 scan_id text,
 scan_started_at timestamptz,
 frozen_config jsonb,
 lease_token text,
 lease_until timestamptz,
 last_scanned_at timestamptz,
 last_error text NOT NULL DEFAULT '',
 retired_at timestamptz,
 created_by text NOT NULL,
 updated_by text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,id)
);
CREATE INDEX project_scan_due ON project_scan_agents(organization_id,next_scan_at) WHERE retired_at IS NULL;

CREATE TABLE project_scan_targets (
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 agent_id text NOT NULL,
 project_id text NOT NULL,
 enabled boolean NOT NULL DEFAULT true,
 PRIMARY KEY(organization_id,agent_id,project_id),
 FOREIGN KEY(organization_id,agent_id) REFERENCES project_scan_agents(organization_id,id),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id)
);

CREATE TABLE project_scan_reports (
 id text PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 agent_id text NOT NULL,
 agent_name text NOT NULL,
 kind text NOT NULL,
 status text NOT NULL CHECK(status IN ('healthy','attention','failed')),
 projects jsonb NOT NULL,
 error text NOT NULL DEFAULT '',
 started_at timestamptz NOT NULL,
 completed_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(organization_id,agent_id) REFERENCES project_scan_agents(organization_id,id)
);
CREATE INDEX project_scan_history ON project_scan_reports(organization_id,completed_at DESC);
CREATE TRIGGER immutable_project_scan_reports BEFORE UPDATE OR DELETE OR TRUNCATE ON project_scan_reports
FOR EACH STATEMENT EXECUTE FUNCTION reject_audit_mutation();

-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
 FOREACH t IN ARRAY ARRAY['project_scan_agents','project_scan_targets','project_scan_reports'] LOOP
  EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',t);
  EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',t);
  EXECUTE format('CREATE POLICY organization_isolation ON %I USING (organization_id=jarvis_current_organization()) WITH CHECK (organization_id=jarvis_current_organization())',t);
 END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
-- Forward-only: retain scan configuration and reports on application rollback.
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Project scan migration is forward-only; roll back the application or apply a forward fix.'; END $$;
-- +goose StatementEnd
