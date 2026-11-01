-- +goose Up
CREATE TABLE income_shops (
 id text PRIMARY KEY, organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 project_id text NOT NULL, credential_id text NOT NULL, title text NOT NULL, origin text NOT NULL,
 enabled boolean NOT NULL DEFAULT false, live boolean NOT NULL DEFAULT false, live_approved boolean NOT NULL DEFAULT false,
 operation_key text NOT NULL, request_hash text NOT NULL,
 version integer NOT NULL DEFAULT 1, created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,id), UNIQUE(organization_id,project_id,id), UNIQUE(organization_id,project_id,operation_key),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id),
 FOREIGN KEY(organization_id,credential_id) REFERENCES provider_credentials(organization_id,id)
);
CREATE UNIQUE INDEX income_one_enabled_shop ON income_shops(organization_id,project_id) WHERE enabled;
CREATE TABLE income_products (
 id text PRIMARY KEY, organization_id text NOT NULL DEFAULT jarvis_current_organization(), project_id text NOT NULL,
 title text NOT NULL, description text NOT NULL, price_grosz bigint NOT NULL CHECK(price_grosz BETWEEN 100 AND 10000000),
 asset_name text NOT NULL, asset_text text NOT NULL, content_hash text NOT NULL,
 status text NOT NULL DEFAULT 'draft' CHECK(status IN ('draft','published','withdrawn')),
 published_shop_id text,
 operation_key text NOT NULL, request_hash text NOT NULL, approved_by text, approved_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(), UNIQUE(organization_id,id), UNIQUE(organization_id,project_id,id), UNIQUE(organization_id,project_id,operation_key),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id),
 FOREIGN KEY(organization_id,project_id,published_shop_id) REFERENCES income_shops(organization_id,project_id,id)
);
CREATE TABLE income_orders (
 id text PRIMARY KEY, organization_id text NOT NULL DEFAULT jarvis_current_organization(), project_id text NOT NULL, shop_id text NOT NULL, product_id text NOT NULL,
 operation_key text NOT NULL, access_hash text NOT NULL, session_id text, checkout_url text NOT NULL DEFAULT '',
 status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','paid','expired','failed')),
 price_grosz bigint NOT NULL, live boolean NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), paid_at timestamptz,
 UNIQUE(organization_id,id), UNIQUE(organization_id,shop_id,operation_key), UNIQUE(session_id),
 FOREIGN KEY(organization_id,project_id,shop_id) REFERENCES income_shops(organization_id,project_id,id),
 FOREIGN KEY(organization_id,project_id,product_id) REFERENCES income_products(organization_id,project_id,id)
);
CREATE TABLE income_payment_events (
 organization_id text NOT NULL DEFAULT jarvis_current_organization(), event_id text NOT NULL, shop_id text NOT NULL,
 request_hash text NOT NULL, outcome text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(organization_id,shop_id,event_id), FOREIGN KEY(organization_id,shop_id) REFERENCES income_shops(organization_id,id)
);
ALTER TABLE radar_article_versions ADD CONSTRAINT radar_versions_org_id_unique UNIQUE(organization_id,id);
CREATE TABLE radar_editorial_reviews (
 ordinal bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 id text PRIMARY KEY, organization_id text NOT NULL DEFAULT jarvis_current_organization(), article_id text NOT NULL, version_id text NOT NULL,
 action text NOT NULL CHECK(action IN ('source_check','verify','reject','publish','withdraw')), content_hash text NOT NULL,
 source_checks jsonb NOT NULL, note text NOT NULL, actor text NOT NULL, operation_key text NOT NULL, request_hash text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(), UNIQUE(organization_id,operation_key),
 FOREIGN KEY(organization_id,article_id) REFERENCES radar_articles(organization_id,id),
 FOREIGN KEY(organization_id,version_id) REFERENCES radar_article_versions(organization_id,id)
);
-- +goose StatementBegin
DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['income_shops','income_products','income_orders','income_payment_events','radar_editorial_reviews'] LOOP
  EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',t);
  EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',t);
  EXECUTE format('CREATE POLICY organization_isolation ON %I USING(organization_id=jarvis_current_organization()) WITH CHECK(organization_id=jarvis_current_organization())',t);
 END LOOP;
END $$;
-- +goose StatementEnd
CREATE TRIGGER immutable_income_payment_events BEFORE UPDATE OR DELETE OR TRUNCATE ON income_payment_events FOR EACH STATEMENT EXECUTE FUNCTION reject_audit_mutation();
CREATE TRIGGER immutable_radar_editorial_reviews BEFORE UPDATE OR DELETE OR TRUNCATE ON radar_editorial_reviews FOR EACH STATEMENT EXECUTE FUNCTION reject_audit_mutation();
-- Publication approves immutable product content. Corrections create a new draft.
-- +goose StatementBegin
CREATE FUNCTION protect_income_product() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF (NEW.organization_id,NEW.project_id,NEW.title,NEW.description,NEW.price_grosz,NEW.asset_name,NEW.asset_text,NEW.content_hash,NEW.operation_key,NEW.request_hash) IS DISTINCT FROM (OLD.organization_id,OLD.project_id,OLD.title,OLD.description,OLD.price_grosz,OLD.asset_name,OLD.asset_text,OLD.content_hash,OLD.operation_key,OLD.request_hash) THEN RAISE EXCEPTION 'Product content is immutable; create a replacement draft'; END IF;
 RETURN NEW; END $$;
-- +goose StatementEnd
CREATE TRIGGER income_product_content_guard BEFORE UPDATE ON income_products FOR EACH ROW EXECUTE FUNCTION protect_income_product();
CREATE INDEX radar_editorial_latest ON radar_editorial_reviews(organization_id,version_id,ordinal DESC);
-- Resolve one exact storefront only. Disabled shops retain signed callbacks and
-- paid downloads; catalog and new-order handlers independently enforce enabled.
-- +goose StatementBegin
CREATE FUNCTION jarvis_income_shop_scope(shop text) RETURNS TABLE(organization_id text) LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,public AS $$ SELECT s.organization_id FROM public.income_shops s WHERE s.id=shop $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION jarvis_income_shop_scope(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION jarvis_income_shop_scope(text) TO jarvis;
GRANT SELECT,INSERT,UPDATE ON income_shops,income_products,income_orders TO jarvis;
GRANT SELECT,INSERT ON income_payment_events,radar_editorial_reviews TO jarvis;
GRANT USAGE,SELECT ON SEQUENCE radar_editorial_reviews_ordinal_seq TO jarvis;
-- +goose StatementBegin
CREATE FUNCTION protect_science_measurement() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
 IF OLD.data->>'execution_kind'='measured_process' AND (NEW.data IS DISTINCT FROM OLD.data OR NEW.title IS DISTINCT FROM OLD.title) THEN RAISE EXCEPTION 'Measured execution records are immutable'; END IF;
 RETURN NEW; END $$;
-- +goose StatementEnd
CREATE TRIGGER science_measurement_guard BEFORE UPDATE ON science_records FOR EACH ROW EXECUTE FUNCTION protect_science_measurement();

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Commerce and editorial journals are forward only; apply a forward fix.'; END $$;
-- +goose StatementEnd

