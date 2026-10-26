-- +goose Up
CREATE TABLE organizations (
 id text PRIMARY KEY,
 external_id text UNIQUE,
 slug text NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9][a-z0-9-]{1,62}$'),
 name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 128),
 status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','suspended')),
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO organizations(id,slug,name) VALUES ('org_bootstrap','bootstrap','Bootstrap organization');

CREATE TABLE organization_memberships (
 organization_id text NOT NULL REFERENCES organizations ON DELETE CASCADE,
 user_id text NOT NULL REFERENCES users ON DELETE CASCADE,
 external_id text UNIQUE,
 role text NOT NULL CHECK (role IN ('admin','operator','viewer')),
 status text NOT NULL DEFAULT 'active' CHECK (status IN ('pending','active','inactive')),
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(organization_id,user_id)
);

INSERT INTO organization_memberships(organization_id,user_id,role)
SELECT 'org_bootstrap',id,role FROM users;

-- A missing organization setting intentionally resolves to NULL. Application
-- queries therefore see no private rows unless the repository has established
-- an explicit transaction-local organization context.
-- +goose StatementBegin
CREATE FUNCTION jarvis_current_organization() RETURNS text
LANGUAGE sql STABLE AS $$
 SELECT NULLIF(current_setting('jarvis.organization_id', true),'')
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
<<tenant_tables>>
DECLARE table_name text;
BEGIN
 FOREACH table_name IN ARRAY ARRAY[
  'projects','objectives','sessions','runs','messages','jobs','generations',
  'job_attempts','results','evidence','artifacts','tool_outputs','decisions',
  'decision_evidence','decision_results','events','outbox','provider_credentials',
  'devices','device_auth_nonces','device_jobs','device_receipts','device_outbox',
  'device_enrollments','approvals','user_tokens','work_items','radar_watchlists',
  'radar_watchlist_items','radar_analysis_runs','radar_refresh_runs',
  'radar_live_news','radar_weekly_reports'
 ] LOOP
  EXECUTE format('ALTER TABLE %I ADD COLUMN organization_id text NOT NULL DEFAULT ''org_bootstrap''', table_name);
  EXECUTE format('ALTER TABLE %I ALTER COLUMN organization_id SET DEFAULT jarvis_current_organization()', table_name);
  EXECUTE format('ALTER TABLE %I ADD CONSTRAINT %I FOREIGN KEY (organization_id) REFERENCES organizations(id)', table_name, table_name || '_organization_fk');
  IF EXISTS (SELECT 1 FROM information_schema.columns c WHERE c.table_schema='public' AND c.table_name=tenant_tables.table_name AND c.column_name='id') THEN
   EXECUTE format('CREATE UNIQUE INDEX %I ON %I(organization_id,id)', table_name || '_organization_id_unique', table_name);
  END IF;
 END LOOP;
END $$;
-- +goose StatementEnd

ALTER TABLE users ADD COLUMN external_id text UNIQUE;
ALTER TABLE user_tokens ADD COLUMN token_type text NOT NULL DEFAULT 'personal' CHECK (token_type IN ('personal','service'));
ALTER TABLE user_tokens ADD COLUMN scopes jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(scopes)='array');
UPDATE user_tokens SET expires_at=created_at+interval '30 days' WHERE expires_at IS NULL;
ALTER TABLE user_tokens ALTER COLUMN expires_at SET NOT NULL;

DROP INDEX IF EXISTS user_tokens_active;
CREATE INDEX user_tokens_active ON user_tokens(organization_id,user_id,created_at DESC) WHERE revoked_at IS NULL;

ALTER TABLE runs ADD COLUMN workflow_name text NOT NULL DEFAULT 'JarvisRunV1';
ALTER TABLE runs ADD COLUMN waiting_reason text NOT NULL DEFAULT '';
ALTER TABLE runs ADD COLUMN next_attempt_at timestamptz;
ALTER TABLE generations ADD COLUMN provider_request_id text NOT NULL DEFAULT '';
ALTER TABLE generations ADD COLUMN next_attempt_at timestamptz;
ALTER TABLE device_jobs ADD COLUMN workflow_name text NOT NULL DEFAULT 'DeviceJobV1';

DROP INDEX IF EXISTS one_active_run;
CREATE UNIQUE INDEX one_active_run ON runs(organization_id,session_id) WHERE status IN ('queued','running','waiting_provider','cancel_requested');
ALTER TABLE runs DROP CONSTRAINT runs_status_check;
ALTER TABLE runs ADD CONSTRAINT runs_status_check CHECK(status IN ('queued','running','waiting_provider','cancel_requested','completed','failed','canceled'));

ALTER TABLE runs DROP CONSTRAINT runs_idempotency_key_key;
ALTER TABLE runs ADD CONSTRAINT runs_organization_idempotency_key UNIQUE(organization_id,idempotency_key);
ALTER TABLE device_jobs DROP CONSTRAINT device_jobs_idempotency_key_key;
ALTER TABLE device_jobs ADD CONSTRAINT device_jobs_organization_idempotency_key UNIQUE(organization_id,idempotency_key);
ALTER TABLE work_items DROP CONSTRAINT work_items_operation_key_key;
ALTER TABLE work_items ADD CONSTRAINT work_items_organization_operation_key UNIQUE(organization_id,operation_key);

DROP INDEX IF EXISTS radar_one_active_refresh;
CREATE UNIQUE INDEX radar_one_active_refresh ON radar_refresh_runs(organization_id) WHERE status='running';
ALTER TABLE radar_live_news DROP CONSTRAINT radar_live_news_url_key;
ALTER TABLE radar_live_news ADD CONSTRAINT radar_live_news_organization_url UNIQUE(organization_id,url);
ALTER TABLE radar_weekly_reports DROP CONSTRAINT radar_weekly_reports_week_ending_key;
ALTER TABLE radar_weekly_reports ADD CONSTRAINT radar_weekly_reports_organization_week UNIQUE(organization_id,week_ending);

-- +goose StatementBegin
DO $$
DECLARE table_name text;
BEGIN
 FOREACH table_name IN ARRAY ARRAY[
  'projects','objectives','sessions','runs','messages','jobs','generations',
  'job_attempts','results','evidence','artifacts','tool_outputs','decisions',
  'decision_evidence','decision_results','events','outbox','provider_credentials',
  'devices','device_auth_nonces','device_jobs','device_receipts','device_outbox',
  'device_enrollments','approvals','user_tokens','work_items','radar_watchlists',
  'radar_watchlist_items','radar_analysis_runs','radar_refresh_runs',
  'radar_live_news','radar_weekly_reports'
 ] LOOP
  EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', table_name);
  EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', table_name);
  EXECUTE format('CREATE POLICY organization_isolation ON %I USING (organization_id=jarvis_current_organization()) WITH CHECK (organization_id=jarvis_current_organization())', table_name);
 END LOOP;
END $$;
-- +goose StatementEnd

-- The application role may select global identity metadata only through
-- organization memberships. Private tables remain guarded by forced RLS.
REVOKE ALL ON organizations, organization_memberships FROM PUBLIC;

-- Authentication happens before an application transaction knows its tenant.
-- These deliberately narrow functions reveal only the organization needed to
-- establish that context. They are owned by the migration role and execute
-- with a fixed search path; the application role cannot query private tables
-- without RLS through them.
-- +goose StatementBegin
CREATE FUNCTION jarvis_authenticate_token(p_hash bytea)
RETURNS TABLE(
 credential_id text, organization_id text, user_id text, user_name text,
 user_email text, membership_role text, membership_status text,
 user_status text, token_type text, scopes jsonb, user_created_at timestamptz
)
LANGUAGE sql SECURITY DEFINER SET search_path=public,pg_temp AS $$
 UPDATE user_tokens t SET last_used_at=CASE
  WHEN t.last_used_at IS NULL OR t.last_used_at < now()-interval '5 minutes' THEN now()
  ELSE t.last_used_at END
 FROM users u, organization_memberships m, organizations o
 WHERE t.token_hash=p_hash AND t.user_id=u.id
  AND m.user_id=u.id AND m.organization_id=t.organization_id
  AND o.id=t.organization_id
  AND t.revoked_at IS NULL AND t.expires_at > now()
  AND u.status='active' AND m.status='active' AND o.status='active'
 RETURNING t.id,t.organization_id,u.id,u.name,u.email,m.role,m.status,
  u.status,t.token_type,t.scopes,u.created_at
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION jarvis_device_identity(p_device_id text)
RETURNS TABLE(organization_id text, public_key bytea, device_status text)
LANGUAGE sql SECURITY DEFINER SET search_path=public,pg_temp AS $$
 SELECT d.organization_id,d.public_key,d.status FROM devices d WHERE d.id=p_device_id
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION jarvis_enrollment_identity(p_enrollment_id text)
RETURNS TABLE(organization_id text, token_hash bytea, enrollment_status text, expires_at timestamptz)
LANGUAGE sql SECURITY DEFINER SET search_path=public,pg_temp AS $$
 SELECT e.organization_id,e.token_hash,e.status,e.expires_at
 FROM device_enrollments e WHERE e.id=p_enrollment_id OR e.ref=p_enrollment_id
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION jarvis_authenticate_token(bytea) FROM PUBLIC;
REVOKE ALL ON FUNCTION jarvis_device_identity(text) FROM PUBLIC;
REVOKE ALL ON FUNCTION jarvis_enrollment_identity(text) FROM PUBLIC;

-- +goose Down
DROP FUNCTION IF EXISTS jarvis_authenticate_token(bytea);
DROP FUNCTION IF EXISTS jarvis_device_identity(text);
DROP FUNCTION IF EXISTS jarvis_enrollment_identity(text);
-- +goose StatementBegin
DO $$
DECLARE table_name text;
BEGIN
 FOREACH table_name IN ARRAY ARRAY[
  'projects','objectives','sessions','runs','messages','jobs','generations',
  'job_attempts','results','evidence','artifacts','tool_outputs','decisions',
  'decision_evidence','decision_results','events','outbox','provider_credentials',
  'devices','device_auth_nonces','device_jobs','device_receipts','device_outbox',
  'device_enrollments','approvals','user_tokens','work_items','radar_watchlists',
  'radar_watchlist_items','radar_analysis_runs','radar_refresh_runs',
  'radar_live_news','radar_weekly_reports'
 ] LOOP
  EXECUTE format('DROP POLICY IF EXISTS organization_isolation ON %I', table_name);
  EXECUTE format('ALTER TABLE %I DISABLE ROW LEVEL SECURITY', table_name);
  EXECUTE format('ALTER TABLE %I DROP CONSTRAINT IF EXISTS %I', table_name, table_name || '_organization_fk');
  EXECUTE format('ALTER TABLE %I DROP COLUMN organization_id', table_name);
 END LOOP;
END $$;
-- +goose StatementEnd
DROP FUNCTION jarvis_current_organization();
DROP TABLE organization_memberships, organizations;
ALTER TABLE users DROP COLUMN external_id;
ALTER TABLE user_tokens DROP COLUMN token_type, DROP COLUMN scopes;
ALTER TABLE runs DROP COLUMN workflow_name, DROP COLUMN waiting_reason, DROP COLUMN next_attempt_at;
ALTER TABLE generations DROP COLUMN provider_request_id, DROP COLUMN next_attempt_at;
ALTER TABLE device_jobs DROP COLUMN workflow_name;
