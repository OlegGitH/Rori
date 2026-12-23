-- +goose Up
CREATE TABLE provider_integrations (
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 provider text NOT NULL CHECK(provider='apinex'),
 enabled boolean NOT NULL DEFAULT false,
 free_only boolean NOT NULL DEFAULT true,
 version integer NOT NULL DEFAULT 1,
 updated_by text NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(organization_id,provider)
);
ALTER TABLE provider_integrations ENABLE ROW LEVEL SECURITY;
ALTER TABLE provider_integrations FORCE ROW LEVEL SECURITY;
CREATE POLICY organization_isolation ON provider_integrations USING(organization_id=jarvis_current_organization()) WITH CHECK(organization_id=jarvis_current_organization());
-- +goose StatementBegin
DO $$ BEGIN IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN GRANT SELECT,INSERT,UPDATE ON provider_integrations TO jarvis;END IF;END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Apply a forward migration; do not remove integration audit history.';END $$;
-- +goose StatementEnd
