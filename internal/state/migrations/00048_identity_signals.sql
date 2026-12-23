-- +goose Up
-- Identity signals: refused authentications and where each token was used
-- from. Refusals happen before an organization is known, so they are written
-- and read only through narrow SECURITY DEFINER functions, like token login.

-- A failed authentication has no organization yet. When the presented token
-- hashes to a known (expired or revoked) token, the failure is attributed to
-- that organization; otherwise it stays platform-level.
CREATE TABLE auth_failures (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 organization_id text REFERENCES organizations,
 method text NOT NULL CHECK (method IN ('bearer','session','device','alien','none')),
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

ALTER TABLE security_findings DROP CONSTRAINT security_findings_kind_check;
ALTER TABLE security_findings ADD CONSTRAINT security_findings_kind_check
 CHECK (kind IN ('threat','swarm','firewall','supply_chain','drift','chaos','red_team','identity','authority'));

-- Records a failed authentication before any organization is known.
-- +goose StatementBegin
CREATE FUNCTION jarvis_record_auth_failure(p_hash bytea, p_method text, p_hint text, p_ip text, p_ua text, p_path text, p_reason text)
RETURNS void LANGUAGE sql SECURITY DEFINER SET search_path=public,pg_temp AS $$
 INSERT INTO auth_failures(organization_id,method,token_hint,remote_ip,user_agent,path,reason)
 SELECT (SELECT t.organization_id FROM user_tokens t WHERE p_hash IS NOT NULL AND t.token_hash=p_hash LIMIT 1),
  p_method,p_hint,p_ip,p_ua,p_path,p_reason
$$;
-- +goose StatementEnd

-- Failures attributed to the organization bound to the transaction, so
-- a tenant can see attacks on its own tokens without reading another tenant's
-- rows.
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
CREATE FUNCTION jarvis_prune_auth_failures(p_days integer) RETURNS bigint
LANGUAGE sql SECURITY DEFINER SET search_path=public,pg_temp AS $$
 WITH removed AS (DELETE FROM auth_failures WHERE created_at<now()-make_interval(days=>p_days) RETURNING 1) SELECT count(*) FROM removed
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION jarvis_record_auth_failure(bytea,text,text,text,text,text,text) FROM PUBLIC;
REVOKE ALL ON FUNCTION jarvis_auth_failures(text,integer,integer) FROM PUBLIC;
REVOKE ALL ON FUNCTION jarvis_auth_failure_bursts(text) FROM PUBLIC;
REVOKE ALL ON FUNCTION jarvis_prune_auth_failures(integer) FROM PUBLIC;
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN
  GRANT EXECUTE ON FUNCTION jarvis_record_auth_failure(bytea,text,text,text,text,text,text),
   jarvis_auth_failures(text,integer,integer),jarvis_auth_failure_bursts(text),jarvis_prune_auth_failures(integer) TO jarvis;
  GRANT USAGE,SELECT ON ALL SEQUENCES IN SCHEMA public TO jarvis;
 END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION IF EXISTS jarvis_prune_auth_failures(integer);
DROP FUNCTION IF EXISTS jarvis_auth_failure_bursts(text);
DROP FUNCTION IF EXISTS jarvis_auth_failures(text,integer,integer);
DROP FUNCTION IF EXISTS jarvis_record_auth_failure(bytea,text,text,text,text,text,text);
ALTER TABLE security_findings DROP CONSTRAINT security_findings_kind_check;
ALTER TABLE security_findings ADD CONSTRAINT security_findings_kind_check
 CHECK (kind IN ('threat','swarm','firewall','supply_chain','drift','chaos','red_team'));
ALTER TABLE user_tokens DROP COLUMN last_ip, DROP COLUMN last_user_agent, DROP COLUMN known_ips;
DROP TABLE auth_failures;
