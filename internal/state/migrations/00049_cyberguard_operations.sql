-- +goose Up
ALTER TABLE approvals DROP CONSTRAINT approvals_operation_key_key;
ALTER TABLE approvals ADD CONSTRAINT approvals_organization_operation_key UNIQUE(organization_id,operation_key);
CREATE TABLE cg_collectors (
 id text PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('COL',number)) STORED UNIQUE,
 project_id text NOT NULL, asset_id text NOT NULL,
 name text NOT NULL CHECK(length(btrim(name)) BETWEEN 1 AND 120),
 vendor text NOT NULL CHECK(vendor IN ('native','application','crowdsec','wazuh','suricata','gateway','verifier')),
 heartbeat_seconds integer NOT NULL CHECK(heartbeat_seconds BETWEEN 15 AND 3600),
 token_hash bytea NOT NULL UNIQUE CHECK(octet_length(token_hash)=32),
 status text NOT NULL DEFAULT 'active' CHECK(status IN ('active','revoked')),
 last_sequence bigint NOT NULL DEFAULT 0 CHECK(last_sequence>=0),
 last_seen timestamptz, last_event_at timestamptz, last_error text NOT NULL DEFAULT '',
 created_by text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,id),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id),
 FOREIGN KEY(organization_id,asset_id) REFERENCES protected_assets(organization_id,id)
);
CREATE UNIQUE INDEX cg_one_native ON cg_collectors(organization_id) WHERE vendor='native' AND status='active';
CREATE UNIQUE INDEX cg_one_gateway ON cg_collectors(organization_id,asset_id) WHERE vendor='gateway' AND status='active';
CREATE TABLE cg_batches (
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 collector_id text NOT NULL, operation_key text NOT NULL CHECK(length(operation_key) BETWEEN 1 AND 160),
 sequence bigint NOT NULL CHECK(sequence>0), request_hash text NOT NULL,
 event_ids text[] NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(organization_id,collector_id,operation_key), UNIQUE(organization_id,collector_id,sequence),
 FOREIGN KEY(organization_id,collector_id) REFERENCES cg_collectors(organization_id,id)
);
CREATE TABLE cg_observations (
 id text PRIMARY KEY, organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('OBS',number)) STORED UNIQUE,
 project_id text NOT NULL, asset_id text NOT NULL, collector_id text,
 source_id text NOT NULL, kind text NOT NULL, severity text NOT NULL,
 summary text NOT NULL, attributes jsonb NOT NULL, synthetic boolean NOT NULL DEFAULT false,
 content_hash text NOT NULL, occurred_at timestamptz NOT NULL, received_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(organization_id,id), UNIQUE(organization_id,collector_id,source_id),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id),
 FOREIGN KEY(organization_id,asset_id) REFERENCES protected_assets(organization_id,id),
 FOREIGN KEY(organization_id,collector_id) REFERENCES cg_collectors(organization_id,id),
 CHECK(severity IN ('info','low','medium','high','critical')),
 CHECK(length(summary)<=2000 AND pg_column_size(attributes)<=32768)
);
CREATE INDEX cg_observations_asset ON cg_observations(organization_id,asset_id,received_at DESC,id DESC);
CREATE INDEX cg_observations_project ON cg_observations(organization_id,project_id,received_at DESC,id DESC);
CREATE TABLE cg_cases (
 id text PRIMARY KEY, organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('CAS',number)) STORED UNIQUE,
 project_id text NOT NULL, title text NOT NULL, asset_ids text[] NOT NULL, observation_ids text[] NOT NULL,
 summary text NOT NULL, status text NOT NULL DEFAULT 'open' CHECK(status IN ('open','investigating','awaiting_review','closed')),
 evidence_id text, operation_key text NOT NULL, request_hash text NOT NULL,
 created_by text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,id), UNIQUE(organization_id,operation_key),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id)
);
CREATE TABLE cg_evidence (
 id text PRIMARY KEY, organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('EVD',number)) STORED UNIQUE,
 project_id text NOT NULL, case_id text, content jsonb NOT NULL CHECK(pg_column_size(content)<=262144),
 content_hash text NOT NULL, actor text NOT NULL, created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(organization_id,id),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id),
 FOREIGN KEY(organization_id,case_id) REFERENCES cg_cases(organization_id,id)
);
ALTER TABLE cg_cases ADD FOREIGN KEY(organization_id,evidence_id) REFERENCES cg_evidence(organization_id,id);
CREATE TABLE cg_patterns (
 id text PRIMARY KEY, organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('PAT',number)) STORED UNIQUE,
 project_id text NOT NULL, name text NOT NULL, event_kind text NOT NULL,
 threshold integer NOT NULL CHECK(threshold BETWEEN 1 AND 1000),window_seconds integer NOT NULL CHECK(window_seconds BETWEEN 10 AND 86400),
 severity text NOT NULL CHECK(severity IN ('low','medium','high','critical')),technique text NOT NULL,rationale text NOT NULL,
 revision integer NOT NULL DEFAULT 1,status text NOT NULL DEFAULT 'proposed' CHECK(status IN ('proposed','active','retired')),
 operation_key text NOT NULL, request_hash text NOT NULL,created_by text NOT NULL, reviewed_by text,
 created_at timestamptz NOT NULL DEFAULT now(), UNIQUE(organization_id,id),UNIQUE(organization_id,operation_key),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id)
);
CREATE TABLE cg_pattern_versions (
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 pattern_id text NOT NULL,revision integer NOT NULL,snapshot jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(organization_id,pattern_id,revision),FOREIGN KEY(organization_id,pattern_id) REFERENCES cg_patterns(organization_id,id)
);
ALTER TABLE threat_hypotheses ADD COLUMN evidence_ids text[] NOT NULL DEFAULT '{}',ADD COLUMN reviewed_by text,ADD COLUMN operation_key text,ADD COLUMN request_hash text;
UPDATE threat_hypotheses SET operation_key='legacy:'||id,request_hash='legacy';
ALTER TABLE threat_hypotheses ALTER COLUMN operation_key SET NOT NULL,ALTER COLUMN request_hash SET NOT NULL;
CREATE UNIQUE INDEX cg_hypothesis_operation ON threat_hypotheses(organization_id,operation_key);
CREATE TABLE cg_hypothesis_versions (
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 hypothesis_id text NOT NULL, revision integer NOT NULL, snapshot jsonb NOT NULL,content_hash text NOT NULL,
 actor text NOT NULL,created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(organization_id,hypothesis_id,revision),FOREIGN KEY(organization_id,hypothesis_id) REFERENCES threat_hypotheses(organization_id,id)
);
INSERT INTO cg_hypothesis_versions(organization_id,hypothesis_id,revision,snapshot,content_hash,actor)
 SELECT organization_id,id,revision,to_jsonb(h),encode(sha256(convert_to(to_jsonb(h)::text,'UTF8')),'hex'),'migration:preserved-current-revision' FROM threat_hypotheses h;
-- Captures actual old/new content, not only a mutable revision counter.
-- +goose StatementBegin
CREATE FUNCTION cg_capture_hypothesis() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO cg_hypothesis_versions(organization_id,hypothesis_id,revision,snapshot,content_hash,actor)
 VALUES(NEW.organization_id,NEW.id,NEW.revision,to_jsonb(NEW),encode(sha256(convert_to(to_jsonb(NEW)::text,'UTF8')),'hex'),COALESCE(NULLIF(current_setting('jarvis.actor',true),''),'system'));
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER cg_hypothesis_history AFTER INSERT OR UPDATE ON threat_hypotheses FOR EACH ROW EXECUTE FUNCTION cg_capture_hypothesis();
-- +goose StatementBegin
CREATE FUNCTION cg_hypothesis_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.revision<=OLD.revision THEN NEW.revision=OLD.revision+1; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER cg_hypothesis_revision BEFORE UPDATE ON threat_hypotheses FOR EACH ROW EXECUTE FUNCTION cg_hypothesis_revision();

CREATE TABLE cg_integrations (
 id text PRIMARY KEY, organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,ref text GENERATED ALWAYS AS (jarvis_ref('INT',number)) STORED UNIQUE,
 project_id text NOT NULL,vendor text NOT NULL CHECK(vendor IN ('crowdsec','wazuh','suricata')),name text NOT NULL,
 asset_id text NOT NULL,collector_id text NOT NULL,notes text NOT NULL DEFAULT '',
 status text NOT NULL DEFAULT 'not_connected' CHECK(status IN ('not_connected','verified','stale','disabled')),
 last_test_at timestamptz,last_error text NOT NULL DEFAULT '',created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,id),UNIQUE(organization_id,collector_id),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id),
 FOREIGN KEY(organization_id,asset_id) REFERENCES protected_assets(organization_id,id),
 FOREIGN KEY(organization_id,collector_id) REFERENCES cg_collectors(organization_id,id)
);
CREATE TABLE cg_signing_keys (
 id text PRIMARY KEY,organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 public_key text NOT NULL,ciphertext bytea NOT NULL,nonce bytea NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,id),UNIQUE(organization_id)
);
CREATE TABLE cg_responses (
 id text PRIMARY KEY,organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,ref text GENERATED ALWAYS AS (jarvis_ref('RSP',number)) STORED UNIQUE,
 project_id text NOT NULL,case_id text NOT NULL,asset_id text NOT NULL,evidence_id text NOT NULL,
 action text NOT NULL CHECK(action IN ('block_ip','rate_limit')),address inet NOT NULL,
 duration_seconds integer NOT NULL CHECK(duration_seconds BETWEEN 30 AND 3600),limit_per_minute integer NOT NULL,
 reason text NOT NULL,proposal_hash text NOT NULL,approval_id text NOT NULL,synthetic boolean NOT NULL DEFAULT false,
 status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','denied','approved','active','verified','expired','rolled_back','unknown','failed','rollback_pending')),
 operation_key text NOT NULL,request_hash text NOT NULL,created_by text NOT NULL,approved_by text,
 created_at timestamptz NOT NULL DEFAULT now(),expires_at timestamptz NOT NULL DEFAULT now()+interval '30 minutes',
 active_until timestamptz,last_error text NOT NULL DEFAULT '',
 UNIQUE(organization_id,id),UNIQUE(organization_id,operation_key),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id),
 FOREIGN KEY(organization_id,case_id) REFERENCES cg_cases(organization_id,id),
 FOREIGN KEY(organization_id,asset_id) REFERENCES protected_assets(organization_id,id),
 FOREIGN KEY(organization_id,evidence_id) REFERENCES cg_evidence(organization_id,id),
 FOREIGN KEY(organization_id,approval_id) REFERENCES approvals(organization_id,id)
);
-- +goose StatementBegin
CREATE FUNCTION cg_response_definition() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF (NEW.organization_id,NEW.project_id,NEW.case_id,NEW.asset_id,NEW.evidence_id,NEW.action,NEW.address,NEW.duration_seconds,NEW.limit_per_minute,NEW.reason,NEW.proposal_hash,NEW.approval_id,NEW.synthetic,NEW.operation_key,NEW.request_hash,NEW.created_by,NEW.expires_at)
 IS DISTINCT FROM
 (OLD.organization_id,OLD.project_id,OLD.case_id,OLD.asset_id,OLD.evidence_id,OLD.action,OLD.address,OLD.duration_seconds,OLD.limit_per_minute,OLD.reason,OLD.proposal_hash,OLD.approval_id,OLD.synthetic,OLD.operation_key,OLD.request_hash,OLD.created_by,OLD.expires_at)
 THEN RAISE EXCEPTION 'CyberGuard response proposal is immutable'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER immutable_response_definition BEFORE UPDATE ON cg_responses FOR EACH ROW EXECUTE FUNCTION cg_response_definition();
CREATE TABLE cg_receipts (
 id text PRIMARY KEY,organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,ref text GENERATED ALWAYS AS (jarvis_ref('RCP',number)) STORED UNIQUE,
 proposal_id text NOT NULL,operation text NOT NULL,previous_hash text NOT NULL,content_hash text NOT NULL,
 public_key text NOT NULL,signature text NOT NULL,evidence jsonb NOT NULL,created_at timestamptz NOT NULL,
 UNIQUE(organization_id,id),UNIQUE(organization_id,proposal_id,operation),
 FOREIGN KEY(organization_id,proposal_id) REFERENCES cg_responses(organization_id,id)
);
CREATE TABLE cg_investigations (
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 task_id text NOT NULL,project_id text NOT NULL,case_id text,evidence_id text NOT NULL,mode text NOT NULL CHECK(mode IN ('investigate','anticipate')),
 PRIMARY KEY(organization_id,task_id),
 FOREIGN KEY(organization_id,task_id) REFERENCES alien_tasks(organization_id,id),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id),
 FOREIGN KEY(organization_id,case_id) REFERENCES cg_cases(organization_id,id),
 FOREIGN KEY(organization_id,evidence_id) REFERENCES cg_evidence(organization_id,id)
);
CREATE TABLE cg_schedules (
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 project_id text NOT NULL,agent_id text NOT NULL,enabled boolean NOT NULL DEFAULT false,
 interval_minutes integer NOT NULL CHECK(interval_minutes BETWEEN 15 AND 10080),
 mode text NOT NULL CHECK(mode IN ('investigate','anticipate')),last_task_id text,next_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(organization_id,project_id,mode),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id),
 FOREIGN KEY(organization_id,agent_id) REFERENCES alien_agents(organization_id,id)
);
CREATE TABLE cg_peers (
 id text PRIMARY KEY,organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 name text NOT NULL,public_key text NOT NULL,status text NOT NULL DEFAULT 'active' CHECK(status IN ('active','revoked')),
 created_at timestamptz NOT NULL DEFAULT now(),UNIQUE(organization_id,id),UNIQUE(organization_id,public_key)
);
CREATE TABLE cg_packages (
 id text PRIMARY KEY,organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 peer_id text,package_hash text NOT NULL,content jsonb NOT NULL,signature text NOT NULL,
 status text NOT NULL DEFAULT 'proposed' CHECK(status IN ('proposed','accepted','rejected','retracted')),
 expires_at timestamptz NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,id),UNIQUE(organization_id,package_hash),
 FOREIGN KEY(organization_id,peer_id) REFERENCES cg_peers(organization_id,id)
);
-- +goose StatementBegin
CREATE FUNCTION cg_immutable_record() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'CyberGuard evidence and history are append-only'; END $$;
-- +goose StatementEnd
-- +goose StatementBegin
DO $$
DECLARE t text;
BEGIN
 FOREACH t IN ARRAY ARRAY['cg_collectors','cg_batches','cg_observations','cg_cases','cg_evidence','cg_patterns','cg_pattern_versions','cg_hypothesis_versions','cg_integrations','cg_signing_keys','cg_responses','cg_receipts','cg_schedules','cg_investigations','cg_peers','cg_packages'] LOOP
  EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',t);
  EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',t);
  EXECUTE format('CREATE POLICY organization_isolation ON %I USING(organization_id=jarvis_current_organization()) WITH CHECK(organization_id=jarvis_current_organization())',t);
  IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN EXECUTE format('GRANT SELECT,INSERT,UPDATE ON %I TO jarvis',t); END IF;
 END LOOP;
 FOREACH t IN ARRAY ARRAY['cg_batches','cg_observations','cg_evidence','cg_pattern_versions','cg_hypothesis_versions','cg_receipts','cg_signing_keys'] LOOP
  EXECUTE format('CREATE TRIGGER immutable_cyberguard_record BEFORE UPDATE OR DELETE ON %I FOR EACH ROW EXECUTE FUNCTION cg_immutable_record()',t);
  IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN EXECUTE format('REVOKE UPDATE,DELETE,TRUNCATE ON %I FROM jarvis',t); END IF;
 END LOOP;
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN GRANT USAGE,SELECT ON ALL SEQUENCES IN SCHEMA public TO jarvis; END IF;
END $$;
-- +goose StatementEnd
-- Resolve only a collector credential; no general RLS bypass is exposed.
-- +goose StatementBegin
CREATE FUNCTION jarvis_cg_collector_identity(p_hash bytea)
RETURNS TABLE(organization_id text,id text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,public AS $$
 SELECT organization_id,id FROM public.cg_collectors WHERE token_hash=p_hash AND status='active'
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION jarvis_cg_collector_identity(bytea) FROM PUBLIC;
-- +goose StatementBegin
DO $$ BEGIN IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN GRANT EXECUTE ON FUNCTION jarvis_cg_collector_identity(bytea) TO jarvis; END IF; END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'CyberGuard operations migration is forward only'; END $$;
-- +goose StatementEnd
