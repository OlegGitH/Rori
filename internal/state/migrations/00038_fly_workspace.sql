-- +goose Up
CREATE TABLE fly_workspace_versions (
 id text PRIMARY KEY,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS ('FLY-'||lpad(number::text,6,'0')) STORED UNIQUE,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 project_id text NOT NULL, version integer NOT NULL CHECK(version>0), ideas jsonb NOT NULL,
 operation_key text NOT NULL, request_hash text NOT NULL, actor text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,id), UNIQUE(organization_id,project_id,version), UNIQUE(organization_id,project_id,operation_key),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id)
);
ALTER TABLE fly_workspace_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE fly_workspace_versions FORCE ROW LEVEL SECURITY;
CREATE POLICY organization_isolation ON fly_workspace_versions USING(organization_id=jarvis_current_organization()) WITH CHECK(organization_id=jarvis_current_organization());
CREATE TRIGGER immutable_fly_workspace BEFORE UPDATE OR DELETE OR TRUNCATE ON fly_workspace_versions FOR EACH STATEMENT EXECUTE FUNCTION reject_audit_mutation();
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN
  GRANT SELECT,INSERT ON fly_workspace_versions TO jarvis;
  GRANT USAGE,SELECT ON SEQUENCE fly_workspace_versions_number_seq TO jarvis;
 END IF;
END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Fly workspace versions require forward fixes; retain saved ideas and their audit history.';END $$;
-- +goose StatementEnd
