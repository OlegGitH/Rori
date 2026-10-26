-- +goose Up
CREATE TABLE inbox_connections (
 id text PRIMARY KEY, organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 project_id text NOT NULL, name text NOT NULL, policy jsonb NOT NULL, secret_hash bytea NOT NULL,
 status text NOT NULL DEFAULT 'enabled' CHECK(status IN ('enabled','disabled')),
 operation_key text NOT NULL, request_hash text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 last_received_at timestamptz, received_count bigint NOT NULL DEFAULT 0,
 UNIQUE(organization_id,id), UNIQUE(organization_id,project_id,id), UNIQUE(organization_id,operation_key),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id)
);
CREATE TABLE inbox_items (
 id text PRIMARY KEY, organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 project_id text NOT NULL, connection_id text NOT NULL, chat_id text NOT NULL, message_id bigint NOT NULL,
 text text NOT NULL, source_chat_id text NOT NULL, source_url text NOT NULL, kind text NOT NULL,
 origin text NOT NULL CHECK(origin IN ('manual_import','telegram_webhook')),
 status text NOT NULL DEFAULT 'pending_classification' CHECK(status='pending_classification'),
 latest_version_id text NOT NULL, source_timestamp timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,id), UNIQUE(organization_id,connection_id,chat_id,message_id),
 FOREIGN KEY(organization_id,project_id,connection_id) REFERENCES inbox_connections(organization_id,project_id,id)
);
CREATE TABLE inbox_versions (
 id text PRIMARY KEY, organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 item_id text NOT NULL, update_id bigint NOT NULL, kind text NOT NULL, text text NOT NULL,
 raw_payload bytea NOT NULL, raw_hash text NOT NULL, content_hash text NOT NULL, request_hash text NOT NULL,
 source_timestamp timestamptz NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,id), UNIQUE(organization_id,item_id,id),
 FOREIGN KEY(organization_id,item_id) REFERENCES inbox_items(organization_id,id)
);
ALTER TABLE inbox_items ADD FOREIGN KEY(organization_id,id,latest_version_id) REFERENCES inbox_versions(organization_id,item_id,id) DEFERRABLE INITIALLY DEFERRED;
CREATE TABLE inbox_deliveries (
 id text PRIMARY KEY, organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 connection_id text NOT NULL, update_id bigint NOT NULL, item_id text NOT NULL, version_id text NOT NULL,
 request_hash text NOT NULL, origin text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,id), UNIQUE(organization_id,connection_id,update_id),
 FOREIGN KEY(organization_id,connection_id) REFERENCES inbox_connections(organization_id,id),
 FOREIGN KEY(organization_id,item_id,version_id) REFERENCES inbox_versions(organization_id,item_id,id)
);
CREATE TABLE inbox_commands (
 id text PRIMARY KEY, organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 item_id text NOT NULL, version_id text NOT NULL, operation_key text NOT NULL,
 kind text NOT NULL DEFAULT 'classify_v1' CHECK(kind='classify_v1'),
 status text NOT NULL DEFAULT 'awaiting_implementation' CHECK(status='awaiting_implementation'),
 created_at timestamptz NOT NULL DEFAULT now(), UNIQUE(organization_id,id), UNIQUE(organization_id,operation_key),
 FOREIGN KEY(organization_id,item_id,version_id) REFERENCES inbox_versions(organization_id,item_id,id)
);
CREATE TABLE inbox_events (
 id text PRIMARY KEY, organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 item_id text NOT NULL, operation text NOT NULL, operation_key text NOT NULL, actor text NOT NULL, outcome text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(), UNIQUE(organization_id,id), UNIQUE(organization_id,operation_key),
 FOREIGN KEY(organization_id,item_id) REFERENCES inbox_items(organization_id,id)
);
CREATE INDEX inbox_latest ON inbox_items(organization_id,project_id,created_at DESC,id DESC);
CREATE INDEX inbox_version_history ON inbox_versions(organization_id,item_id,created_at,id);
CREATE TRIGGER immutable_inbox_events BEFORE UPDATE OR DELETE OR TRUNCATE ON inbox_events FOR EACH STATEMENT EXECUTE FUNCTION reject_audit_mutation();
CREATE TRIGGER immutable_inbox_versions BEFORE UPDATE OR DELETE OR TRUNCATE ON inbox_versions FOR EACH STATEMENT EXECUTE FUNCTION reject_audit_mutation();
CREATE TRIGGER immutable_inbox_deliveries BEFORE UPDATE OR DELETE OR TRUNCATE ON inbox_deliveries FOR EACH STATEMENT EXECUTE FUNCTION reject_audit_mutation();
-- +goose StatementBegin
DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['inbox_connections','inbox_items','inbox_versions','inbox_deliveries','inbox_commands','inbox_events'] LOOP
  EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',t);
  EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',t);
  EXECUTE format('CREATE POLICY organization_isolation ON %I USING(organization_id=jarvis_current_organization()) WITH CHECK(organization_id=jarvis_current_organization())',t);
  IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN
   EXECUTE format('GRANT SELECT,INSERT ON %I TO jarvis',t);
  END IF;
 END LOOP;
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN GRANT UPDATE ON inbox_connections,inbox_items TO jarvis;END IF;
END $$;
-- +goose StatementEnd
-- Narrow secret verifier projection before authenticated organization scope is available.
-- Returns no source material or plaintext secret. Only random connection IDs are accepted.
-- +goose StatementBegin
CREATE FUNCTION jarvis_inbox_webhook_identity(p_id text)
RETURNS TABLE(organization_id text,secret_hash bytea)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,public AS $$
 SELECT c.organization_id,c.secret_hash FROM public.inbox_connections c
 JOIN public.organizations o ON o.id=c.organization_id
 JOIN public.projects p ON p.organization_id=c.organization_id AND p.id=c.project_id
 WHERE c.id=p_id AND c.status='enabled' AND o.status='active' AND p.status<>'archived'
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION jarvis_inbox_webhook_identity(text) FROM PUBLIC;
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN GRANT EXECUTE ON FUNCTION jarvis_inbox_webhook_identity(text) TO jarvis;END IF;
END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Inbox migrations require a forward fix; preserve sources and delivery receipts.';END $$;
-- +goose StatementEnd
