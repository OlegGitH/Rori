-- +goose Up
-- CyberGuard 0.1: identity telemetry, honeytokens, the protected-asset
-- inventory and threat hypotheses. Private rows keep forced row-level
-- security; the two global pieces (failed authentication and honeytoken
-- lookup) go through narrow SECURITY DEFINER functions, like token login.

-- A failed authentication has no organization yet. When the presented token
-- hashes to a known (expired or revoked) token, the failure is attributed to
-- that organization; otherwise it stays platform-level.
CREATE TABLE auth_failures (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 organization_id text REFERENCES organizations,
 method text NOT NULL CHECK (method IN ('bearer','honeytoken','session','device','alien','none')),
 token_hint text NOT NULL DEFAULT '' CHECK (length(token_hint) <= 16),
 remote_ip text NOT NULL DEFAULT '' CHECK (length(remote_ip) <= 64),
 user_agent text NOT NULL DEFAULT '' CHECK (length(user_agent) <= 200),
 path text NOT NULL DEFAULT '' CHECK (length(path) <= 200),
 reason text NOT NULL DEFAULT '' CHECK (length(reason) <= 120),
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX auth_failures_ip ON auth_failures(remote_ip, created_at DESC);
CREATE INDEX auth_failures_organization ON auth_failures(organization_id, created_at DESC);
REVOKE ALL ON auth_failures FROM PUBLIC;

ALTER TABLE user_tokens
 ADD COLUMN last_ip text NOT NULL DEFAULT '',
 ADD COLUMN last_user_agent text NOT NULL DEFAULT '',
 ADD COLUMN known_ips text[] NOT NULL DEFAULT '{}';

-- A honeytoken looks like a personal token and never grants anything. Any
-- use of it proves that something copied it from where it was planted.
CREATE TABLE honeytokens (
 id text PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('HNY', number)) STORED UNIQUE,
 label text NOT NULL CHECK (length(btrim(label)) BETWEEN 1 AND 120),
 placement text NOT NULL DEFAULT '' CHECK (length(placement) <= 500),
 token_hash bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
 created_by text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 revoked_at timestamptz,
 last_tripped_at timestamptz,
 trips integer NOT NULL DEFAULT 0,
 UNIQUE(organization_id,id)
);
ALTER TABLE honeytokens ENABLE ROW LEVEL SECURITY;
ALTER TABLE honeytokens FORCE ROW LEVEL SECURITY;
CREATE POLICY organization_isolation ON honeytokens USING(organization_id=jarvis_current_organization()) WITH CHECK(organization_id=jarvis_current_organization());

CREATE TABLE protected_assets (
 id text PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('AST', number)) STORED UNIQUE,
 name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 120),
 kind text NOT NULL CHECK (kind IN ('application','service','endpoint','database','identity_provider','repository')),
 url text NOT NULL DEFAULT '' CHECK (length(url) <= 500),
 version text NOT NULL DEFAULT '' CHECK (length(version) <= 64),
 exposure text NOT NULL DEFAULT 'private' CHECK (exposure IN ('private','invited','public')),
 owner text NOT NULL DEFAULT '' CHECK (length(owner) <= 120),
 telemetry text[] NOT NULL DEFAULT '{}',
 notes text NOT NULL DEFAULT '' CHECK (length(notes) <= 2000),
 status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','retired')),
 created_by text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,id)
);
ALTER TABLE protected_assets ENABLE ROW LEVEL SECURITY;
ALTER TABLE protected_assets FORCE ROW LEVEL SECURITY;
CREATE POLICY organization_isolation ON protected_assets USING(organization_id=jarvis_current_organization()) WITH CHECK(organization_id=jarvis_current_organization());

CREATE TABLE threat_hypotheses (
 id text PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('THR', number)) STORED UNIQUE,
 title text NOT NULL CHECK (length(btrim(title)) BETWEEN 1 AND 200),
 horizon_days integer NOT NULL CHECK (horizon_days IN (7,30,90)),
 status text NOT NULL DEFAULT 'proposed' CHECK (status IN ('proposed','under_review','supported','contradicted','expired','unresolved')),
 assets text[] NOT NULL DEFAULT '{}',
 fields jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(fields)='object'),
 owner text NOT NULL DEFAULT '' CHECK (length(owner) <= 120),
 review_at timestamptz NOT NULL,
 expires_at timestamptz NOT NULL,
 revision integer NOT NULL DEFAULT 1,
 created_by text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,id)
);
ALTER TABLE threat_hypotheses ENABLE ROW LEVEL SECURITY;
ALTER TABLE threat_hypotheses FORCE ROW LEVEL SECURITY;
CREATE POLICY organization_isolation ON threat_hypotheses USING(organization_id=jarvis_current_organization()) WITH CHECK(organization_id=jarvis_current_organization());

ALTER TABLE security_findings DROP CONSTRAINT security_findings_kind_check;
ALTER TABLE security_findings ADD CONSTRAINT security_findings_kind_check
 CHECK (kind IN ('threat','swarm','firewall','supply_chain','drift','chaos','red_team','identity','authority','honeytoken'));

-- Records a failed authentication before any organization is known.
-- +goose StatementBegin
CREATE FUNCTION jarvis_record_auth_failure(p_hash bytea, p_method text, p_hint text, p_ip text, p_ua text, p_path text, p_reason text)
RETURNS void LANGUAGE sql SECURITY DEFINER SET search_path=public,pg_temp AS $$
 INSERT INTO auth_failures(organization_id,method,token_hint,remote_ip,user_agent,path,reason)
 SELECT COALESCE(
  (SELECT t.organization_id FROM user_tokens t WHERE p_hash IS NOT NULL AND t.token_hash=p_hash LIMIT 1),
  (SELECT h.organization_id FROM honeytokens h WHERE p_hash IS NOT NULL AND h.token_hash=p_hash LIMIT 1)),
  p_method,p_hint,p_ip,p_ua,p_path,p_reason
$$;
-- +goose StatementEnd

-- Resolves a presented token to an active honeytoken, if it is one.
-- +goose StatementBegin
CREATE FUNCTION jarvis_honeytoken_identity(p_hash bytea)
RETURNS TABLE(organization_id text, id text, label text, placement text)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=public,pg_temp AS $$
 SELECT h.organization_id,h.id,h.label,h.placement FROM honeytokens h WHERE h.token_hash=p_hash AND h.revoked_at IS NULL
$$;
-- +goose StatementEnd

-- Failures attributed to the organization bound to the transaction, plus a
-- count of unattributed ones, so a tenant can see attacks on its own tokens
-- without reading another tenant's rows.
-- +goose StatementBegin
CREATE FUNCTION jarvis_auth_failures(p_org text, p_hours integer, p_limit integer)
RETURNS TABLE(id bigint, method text, token_hint text, remote_ip text, user_agent text, path text, reason text, created_at timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=public,pg_temp AS $$
 SELECT f.id,f.method,f.token_hint,f.remote_ip,f.user_agent,f.path,f.reason,f.created_at FROM auth_failures f
 WHERE f.organization_id=p_org AND f.created_at>now()-make_interval(hours=>p_hours) ORDER BY f.created_at DESC LIMIT p_limit
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION jarvis_auth_failure_bursts(p_org text)
RETURNS TABLE(remote_ip text, failures bigint, first_at timestamptz, last_at timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=public,pg_temp AS $$
 SELECT f.remote_ip,count(*),min(f.created_at),max(f.created_at) FROM auth_failures f
 WHERE (f.organization_id=p_org OR (f.organization_id IS NULL AND p_org=(SELECT min(o.id) FROM organizations o WHERE o.status='active')))
  AND f.created_at>now()-interval '1 hour'
 GROUP BY f.remote_ip HAVING count(*)>=20
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION jarvis_unattributed_auth_failures(p_hours integer) RETURNS bigint
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=public,pg_temp AS $$
 SELECT count(*) FROM auth_failures f WHERE f.organization_id IS NULL AND f.created_at>now()-make_interval(hours=>p_hours)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION jarvis_prune_auth_failures(p_days integer) RETURNS bigint
LANGUAGE sql SECURITY DEFINER SET search_path=public,pg_temp AS $$
 WITH removed AS (DELETE FROM auth_failures WHERE created_at<now()-make_interval(days=>p_days) RETURNING 1) SELECT count(*) FROM removed
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION jarvis_record_auth_failure(bytea,text,text,text,text,text,text) FROM PUBLIC;
REVOKE ALL ON FUNCTION jarvis_honeytoken_identity(bytea) FROM PUBLIC;
REVOKE ALL ON FUNCTION jarvis_auth_failures(text,integer,integer) FROM PUBLIC;
REVOKE ALL ON FUNCTION jarvis_auth_failure_bursts(text) FROM PUBLIC;
REVOKE ALL ON FUNCTION jarvis_unattributed_auth_failures(integer) FROM PUBLIC;
REVOKE ALL ON FUNCTION jarvis_prune_auth_failures(integer) FROM PUBLIC;
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN
  GRANT EXECUTE ON FUNCTION jarvis_record_auth_failure(bytea,text,text,text,text,text,text),jarvis_honeytoken_identity(bytea),
   jarvis_auth_failures(text,integer,integer),jarvis_auth_failure_bursts(text),jarvis_unattributed_auth_failures(integer),jarvis_prune_auth_failures(integer) TO jarvis;
  GRANT SELECT,INSERT,UPDATE,DELETE ON honeytokens,protected_assets,threat_hypotheses TO jarvis;
  GRANT USAGE,SELECT ON ALL SEQUENCES IN SCHEMA public TO jarvis;
 END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION IF EXISTS jarvis_prune_auth_failures(integer);
DROP FUNCTION IF EXISTS jarvis_unattributed_auth_failures(integer);
DROP FUNCTION IF EXISTS jarvis_auth_failure_bursts(text);
DROP FUNCTION IF EXISTS jarvis_auth_failures(text,integer,integer);
DROP FUNCTION IF EXISTS jarvis_honeytoken_identity(bytea);
DROP FUNCTION IF EXISTS jarvis_record_auth_failure(bytea,text,text,text,text,text,text);
ALTER TABLE security_findings DROP CONSTRAINT security_findings_kind_check;
ALTER TABLE security_findings ADD CONSTRAINT security_findings_kind_check
 CHECK (kind IN ('threat','swarm','firewall','supply_chain','drift','chaos','red_team'));
DROP TABLE threat_hypotheses, protected_assets, honeytokens;
ALTER TABLE user_tokens DROP COLUMN last_ip, DROP COLUMN last_user_agent, DROP COLUMN known_ips;
DROP TABLE auth_failures;
