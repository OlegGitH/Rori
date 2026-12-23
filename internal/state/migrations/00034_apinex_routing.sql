-- +goose Up
CREATE TABLE apinex_routing_rules (
 organization_id text PRIMARY KEY DEFAULT jarvis_current_organization() REFERENCES organizations,
 enabled boolean NOT NULL DEFAULT false,
 slots jsonb NOT NULL CHECK(jsonb_typeof(slots)='object'),
 version integer NOT NULL CHECK(version>0),
 catalog_checked_at timestamptz,
 updated_by text NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE apinex_routing_rules ENABLE ROW LEVEL SECURITY;
ALTER TABLE apinex_routing_rules FORCE ROW LEVEL SECURITY;
CREATE POLICY organization_isolation ON apinex_routing_rules USING(organization_id=jarvis_current_organization()) WITH CHECK(organization_id=jarvis_current_organization());
-- +goose StatementBegin
DO $$ BEGIN IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN GRANT SELECT,INSERT,UPDATE ON apinex_routing_rules TO jarvis;END IF;END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Use a forward migration; preserve routing history in audit events and frozen runs.';END $$;
-- +goose StatementEnd
