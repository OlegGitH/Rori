-- +goose Up
-- Platform level: who may create and suspend tenants, per-tenant limits, and
-- which projects a tenant may see. None of this loosens row-level security.
-- A shared project reaches another tenant only through a narrow, read-only
-- projection (jarvis_shared_projects); the tenant never reads the source rows.

-- A platform administrator is a person who runs the whole installation. It is
-- separate from an organization administrator, who runs one tenant.
CREATE TABLE platform_admins (
 user_id text PRIMARY KEY REFERENCES users ON DELETE CASCADE,
 granted_by text NOT NULL DEFAULT 'system',
 created_at timestamptz NOT NULL DEFAULT now()
);

-- 0 means unlimited, so existing organizations keep working unchanged.
ALTER TABLE organizations
 ADD COLUMN max_users integer NOT NULL DEFAULT 0 CHECK (max_users BETWEEN 0 AND 100000),
 ADD COLUMN max_projects integer NOT NULL DEFAULT 0 CHECK (max_projects BETWEEN 0 AND 100000),
 ADD COLUMN status_reason text NOT NULL DEFAULT '' CHECK (length(status_reason) <= 500),
 ADD COLUMN created_by text NOT NULL DEFAULT 'system';

CREATE TABLE project_grants (
 id text PRIMARY KEY,
 project_id text NOT NULL,
 source_organization_id text NOT NULL REFERENCES organizations,
 target_organization_id text NOT NULL REFERENCES organizations,
 note text NOT NULL DEFAULT '' CHECK (length(note) <= 500),
 granted_by text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 revoked_at timestamptz,
 revoked_by text NOT NULL DEFAULT '',
 CHECK (source_organization_id <> target_organization_id),
 FOREIGN KEY (source_organization_id, project_id) REFERENCES projects(organization_id, id)
);
CREATE UNIQUE INDEX project_grants_active ON project_grants(project_id, target_organization_id) WHERE revoked_at IS NULL;
CREATE INDEX project_grants_target ON project_grants(target_organization_id, created_at DESC) WHERE revoked_at IS NULL;

-- Counts across tenants, for the platform console only. They reveal sizes, not rows.
-- +goose StatementBegin
CREATE FUNCTION jarvis_platform_counts()
RETURNS TABLE(organization_id text, users bigint, projects bigint)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,public AS $$
 SELECT o.id,
  (SELECT count(*) FROM public.organization_memberships m WHERE m.organization_id=o.id AND m.status<>'inactive'),
  (SELECT count(*) FROM public.projects p WHERE p.organization_id=o.id AND p.status<>'archived')
 FROM public.organizations o
$$;
-- +goose StatementEnd

-- Every grant with the names a platform administrator needs to read it.
-- +goose StatementBegin
CREATE FUNCTION jarvis_platform_project_grants()
RETURNS TABLE(id text, project_id text, project_title text, source_organization_id text, source_organization_name text,
 target_organization_id text, target_organization_name text, note text, granted_by text, created_at timestamptz, revoked_at timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,public AS $$
 SELECT g.id,g.project_id,p.title,g.source_organization_id,so.name,g.target_organization_id,tg.name,
  g.note,g.granted_by,g.created_at,g.revoked_at
 FROM public.project_grants g
 JOIN public.projects p ON p.organization_id=g.source_organization_id AND p.id=g.project_id
 JOIN public.organizations so ON so.id=g.source_organization_id
 JOIN public.organizations tg ON tg.id=g.target_organization_id
 ORDER BY (g.revoked_at IS NULL) DESC, g.created_at DESC
 LIMIT 500
$$;
-- +goose StatementEnd

-- What one tenant may see of projects shared with it. Deliberately narrow:
-- no repository, logs, owner, budget, task or customer data. A revoked grant,
-- an archived project and a suspended organization on either side disappear.
-- +goose StatementBegin
CREATE FUNCTION jarvis_shared_projects(p_org text)
RETURNS TABLE(grant_id text, project_id text, ref text, title text, description text, status text,
 development_status text, deployment_status text, version text, application_url text,
 source_organization_name text, granted_at timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,public AS $$
 SELECT g.id,p.id,p.ref,p.title,p.description,p.status,p.development_status,p.deployment_status,
  p.version,p.application_url,so.name,g.created_at
 FROM public.project_grants g
 JOIN public.projects p ON p.organization_id=g.source_organization_id AND p.id=g.project_id
 JOIN public.organizations so ON so.id=g.source_organization_id AND so.status='active'
 JOIN public.organizations tg ON tg.id=g.target_organization_id AND tg.status='active'
 WHERE g.target_organization_id=p_org AND g.revoked_at IS NULL AND p.status<>'archived'
 ORDER BY p.title,p.id
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION jarvis_platform_counts() FROM PUBLIC;
REVOKE ALL ON FUNCTION jarvis_platform_project_grants() FROM PUBLIC;
REVOKE ALL ON FUNCTION jarvis_shared_projects(text) FROM PUBLIC;
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN
  GRANT EXECUTE ON FUNCTION jarvis_platform_counts(),jarvis_platform_project_grants(),jarvis_shared_projects(text) TO jarvis;
 END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION IF EXISTS jarvis_shared_projects(text);
DROP FUNCTION IF EXISTS jarvis_platform_project_grants();
DROP FUNCTION IF EXISTS jarvis_platform_counts();
DROP TABLE project_grants;
ALTER TABLE organizations DROP COLUMN max_users, DROP COLUMN max_projects, DROP COLUMN status_reason, DROP COLUMN created_by;
DROP TABLE platform_admins;
