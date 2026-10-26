-- +goose Up
CREATE TABLE radar_articles (
 id text PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('SCI',number)) STORED UNIQUE,
 project_id text NOT NULL,
 slug text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,id), UNIQUE(organization_id,slug),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id)
);
CREATE TABLE radar_article_versions (
 id text PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 article_id text NOT NULL,
 version integer NOT NULL CHECK(version>0),
 operation_key text NOT NULL,
 request_hash text NOT NULL,
 content jsonb NOT NULL,
 actor text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,article_id,version), UNIQUE(organization_id,operation_key),
 FOREIGN KEY(organization_id,article_id) REFERENCES radar_articles(organization_id,id)
);
CREATE INDEX radar_article_versions_latest ON radar_article_versions(organization_id,article_id,version DESC);
ALTER TABLE radar_articles ENABLE ROW LEVEL SECURITY;
ALTER TABLE radar_articles FORCE ROW LEVEL SECURITY;
ALTER TABLE radar_article_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE radar_article_versions FORCE ROW LEVEL SECURITY;
CREATE POLICY organization_isolation ON radar_articles USING(organization_id=jarvis_current_organization()) WITH CHECK(organization_id=jarvis_current_organization());
CREATE POLICY organization_isolation ON radar_article_versions USING(organization_id=jarvis_current_organization()) WITH CHECK(organization_id=jarvis_current_organization());
CREATE TRIGGER immutable_radar_article_versions BEFORE UPDATE OR DELETE OR TRUNCATE ON radar_article_versions FOR EACH STATEMENT EXECUTE FUNCTION reject_audit_mutation();
GRANT SELECT,INSERT ON radar_articles,radar_article_versions TO jarvis;
GRANT USAGE,SELECT ON SEQUENCE radar_articles_number_seq TO jarvis;
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Radar article history is forward-only; apply a forward fix.'; END $$;
-- +goose StatementEnd
