-- +goose Up
CREATE TABLE alien_project_context (
 id text PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 project_id text NOT NULL, version integer NOT NULL CHECK(version>0),
 operation_key text NOT NULL, request_hash text NOT NULL, content jsonb NOT NULL,
 actor text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,project_id,version), UNIQUE(organization_id,project_id,operation_key),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id)
);
ALTER TABLE alien_project_context ENABLE ROW LEVEL SECURITY;
ALTER TABLE alien_project_context FORCE ROW LEVEL SECURITY;
CREATE POLICY organization_isolation ON alien_project_context
 USING(organization_id=jarvis_current_organization()) WITH CHECK(organization_id=jarvis_current_organization());
CREATE TRIGGER immutable_alien_project_context BEFORE UPDATE OR DELETE OR TRUNCATE ON alien_project_context
 FOR EACH STATEMENT EXECUTE FUNCTION reject_audit_mutation();
ALTER TABLE alien_entries DROP CONSTRAINT alien_entries_kind_check;
ALTER TABLE alien_entries ADD CONSTRAINT alien_entries_kind_check CHECK(kind IN ('checkpoint','report','review','handover'));
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Project context is forward-only; apply a forward fix.'; END $$;
-- +goose StatementEnd
