-- +goose Up
ALTER TABLE inbox_items DROP CONSTRAINT inbox_items_status_check;
ALTER TABLE inbox_items ADD CONSTRAINT inbox_items_status_check CHECK(status IN ('pending_classification','saved','tagged','archived'));
ALTER TABLE inbox_items DROP CONSTRAINT inbox_items_origin_check;
ALTER TABLE inbox_items ADD CONSTRAINT inbox_items_origin_check CHECK(origin IN ('manual_import','telegram_webhook','telegram_polling'));
ALTER TABLE inbox_items ADD COLUMN tags jsonb NOT NULL DEFAULT '[]' CHECK(jsonb_typeof(tags)='array' AND jsonb_array_length(tags)<=12),ADD COLUMN annotation_revision integer NOT NULL DEFAULT 0,ADD COLUMN sender_id text NOT NULL DEFAULT '';
ALTER TABLE inbox_versions ADD COLUMN metadata jsonb NOT NULL DEFAULT '{}';
ALTER TABLE inbox_items ADD COLUMN search_document tsvector GENERATED ALWAYS AS (to_tsvector('simple',text)) STORED;
CREATE INDEX inbox_keyword_search ON inbox_items USING gin(search_document);
CREATE INDEX inbox_tag_search ON inbox_items USING gin(tags);
ALTER TABLE inbox_items ALTER COLUMN status SET DEFAULT 'saved';
INSERT INTO inbox_events(id,organization_id,item_id,operation,operation_key,actor,outcome)
 SELECT md5('manual-mvp/'||id),organization_id,id,'workflow.manual_enabled','manual-mvp/'||id,'system:migration50','saved' FROM inbox_items WHERE status='pending_classification';
UPDATE inbox_items SET status='saved' WHERE status='pending_classification';
CREATE TABLE inbox_bot_transports (
 connection_id text PRIMARY KEY,organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 project_id text NOT NULL,bot_id text NOT NULL UNIQUE,username text NOT NULL,ciphertext bytea NOT NULL,nonce bytea NOT NULL,key_version integer NOT NULL,token_hash bytea NOT NULL CHECK(octet_length(token_hash)=32),
 enabled boolean NOT NULL DEFAULT false,revision integer NOT NULL DEFAULT 1,
 next_offset bigint NOT NULL DEFAULT 0 CHECK(next_offset>=0),lease_key text,lease_until timestamptz,
 next_poll_at timestamptz NOT NULL DEFAULT now(),last_poll_at timestamptz,last_delivery_at timestamptz,
 verified_at timestamptz NOT NULL DEFAULT now(),last_error text NOT NULL DEFAULT '',error_code text NOT NULL DEFAULT '',
 created_by text NOT NULL REFERENCES users,updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,connection_id),FOREIGN KEY(organization_id,project_id,connection_id) REFERENCES inbox_connections(organization_id,project_id,id)
);
CREATE TABLE inbox_rejections (
 id text PRIMARY KEY,organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 connection_id text NOT NULL,update_id bigint NOT NULL,request_hash text NOT NULL,reason text NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,connection_id,update_id,request_hash),FOREIGN KEY(organization_id,connection_id) REFERENCES inbox_connections(organization_id,id)
);
CREATE TABLE inbox_exports (
 id text PRIMARY KEY,organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 project_id text NOT NULL,format text NOT NULL CHECK(format='markdown'),content text NOT NULL CHECK(octet_length(content)<=4194304),content_hash text NOT NULL,
 manifest jsonb NOT NULL,operation_key text NOT NULL,request_hash text NOT NULL,created_by text NOT NULL REFERENCES users,created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,id),UNIQUE(organization_id,project_id,operation_key),FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id)
);
CREATE TABLE inbox_experiments (
 id text PRIMARY KEY,organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 project_id text NOT NULL,income_project_id text NOT NULL,title text NOT NULL,offer text NOT NULL,
 planned_hours_low integer NOT NULL DEFAULT 40,planned_hours_high integer NOT NULL DEFAULT 80,
 interview_target integer NOT NULL DEFAULT 5,tester_target integer NOT NULL DEFAULT 3,paying_target integer NOT NULL DEFAULT 3,
 chosen_problem text NOT NULL DEFAULT '',started_at timestamptz,created_by text NOT NULL REFERENCES users,created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,id),UNIQUE(organization_id,project_id),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id),FOREIGN KEY(organization_id,income_project_id) REFERENCES projects(organization_id,id),
 CHECK(planned_hours_low>=0 AND planned_hours_high>=planned_hours_low)
);
CREATE TABLE inbox_experiment_records (
 id text PRIMARY KEY,organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 experiment_id text NOT NULL,kind text NOT NULL CHECK(kind IN ('interview','expense','effort','decision')),participant_alias text NOT NULL DEFAULT '',
 content jsonb NOT NULL,amount_minor bigint,minutes integer,
 operation_key text NOT NULL,request_hash text NOT NULL,created_by text NOT NULL REFERENCES users,created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,id),UNIQUE(organization_id,experiment_id,operation_key),
 FOREIGN KEY(organization_id,experiment_id) REFERENCES inbox_experiments(organization_id,id)
);
CREATE TABLE inbox_experiment_participants (
 id text PRIMARY KEY,organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 experiment_id text NOT NULL,user_id text NOT NULL,alias text NOT NULL,consented_at timestamptz NOT NULL DEFAULT now(),created_by text NOT NULL REFERENCES users,
 UNIQUE(organization_id,id),UNIQUE(organization_id,experiment_id,user_id),UNIQUE(organization_id,experiment_id,alias),
 FOREIGN KEY(organization_id,experiment_id) REFERENCES inbox_experiments(organization_id,id),
 FOREIGN KEY(organization_id,user_id) REFERENCES organization_memberships(organization_id,user_id)
);
CREATE TABLE inbox_activity (
 id text PRIMARY KEY,organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 project_id text NOT NULL,user_id text NOT NULL REFERENCES users,operation text NOT NULL CHECK(operation IN ('view','search','tag','export')),
 operation_key text NOT NULL,eligible boolean NOT NULL DEFAULT false,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(organization_id,project_id,operation_key),FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id)
);
CREATE INDEX inbox_retention_activity ON inbox_activity(organization_id,project_id,user_id,created_at) WHERE eligible;
-- +goose StatementBegin
CREATE FUNCTION inbox_freeze_started_pilot() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.started_at IS NOT NULL AND (NEW.started_at,NEW.chosen_problem,NEW.interview_target,NEW.tester_target,NEW.paying_target,NEW.project_id,NEW.income_project_id) IS DISTINCT FROM (OLD.started_at,OLD.chosen_problem,OLD.interview_target,OLD.tester_target,OLD.paying_target,OLD.project_id,OLD.income_project_id)
 THEN RAISE EXCEPTION 'Started pilot definition is immutable'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER immutable_started_pilot BEFORE UPDATE ON inbox_experiments FOR EACH ROW EXECUTE FUNCTION inbox_freeze_started_pilot();
-- +goose StatementBegin
DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['inbox_bot_transports','inbox_rejections','inbox_exports','inbox_experiments','inbox_experiment_records','inbox_experiment_participants','inbox_activity'] LOOP
 EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',t);
 EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',t);
 EXECUTE format('CREATE POLICY organization_isolation ON %I USING(organization_id=jarvis_current_organization()) WITH CHECK(organization_id=jarvis_current_organization())',t);
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN EXECUTE format('GRANT SELECT,INSERT ON %I TO jarvis',t); END IF;
 END LOOP;
 FOREACH t IN ARRAY ARRAY['inbox_rejections','inbox_exports','inbox_experiment_records','inbox_experiment_participants','inbox_activity'] LOOP
 EXECUTE format('CREATE TRIGGER immutable_inbox_pilot BEFORE UPDATE OR DELETE OR TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION reject_audit_mutation()',t);
 END LOOP;
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN GRANT UPDATE ON inbox_bot_transports,inbox_experiments TO jarvis; END IF;
END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Inbox pilot migrations are forward-only; preserve messages, interviews and export receipts.'; END $$;
-- +goose StatementEnd
