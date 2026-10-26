-- +goose Up
CREATE TABLE organization_working_rules (
 id text PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 version integer NOT NULL CHECK(version > 0),
 operation_key text NOT NULL, request_hash text NOT NULL,
 content jsonb NOT NULL, actor text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,version), UNIQUE(organization_id,operation_key)
);
ALTER TABLE organization_working_rules ENABLE ROW LEVEL SECURITY;
ALTER TABLE organization_working_rules FORCE ROW LEVEL SECURITY;
CREATE POLICY organization_isolation ON organization_working_rules
 USING(organization_id=jarvis_current_organization()) WITH CHECK(organization_id=jarvis_current_organization());
CREATE TRIGGER immutable_working_rules BEFORE UPDATE OR DELETE OR TRUNCATE ON organization_working_rules
 FOR EACH STATEMENT EXECUTE FUNCTION reject_audit_mutation();
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN
  GRANT SELECT,INSERT ON organization_working_rules TO jarvis;
 END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Working rules are immutable; apply a forward fix.'; END $$;
-- +goose StatementEnd
