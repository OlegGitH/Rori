-- +goose Up
ALTER TABLE projects ADD COLUMN website_auth_required boolean NOT NULL DEFAULT true;
ALTER TABLE projects ADD COLUMN website_access_version integer NOT NULL DEFAULT 0;
ALTER TABLE projects ADD COLUMN website_access_updated_by text NOT NULL DEFAULT 'system';
ALTER TABLE projects ADD COLUMN website_access_updated_at timestamptz NOT NULL DEFAULT now();
ALTER TABLE projects ADD COLUMN website_access_operation_key text NOT NULL DEFAULT '';

-- Deliberately narrow public projection. Never return customer records, IDs,
-- organization details, private descriptions, or financial data. Unknown,
-- archived, and suspended projects have the same private response.
-- +goose StatementBegin
CREATE FUNCTION jarvis_project_site_requires_auth(p_id text) RETURNS boolean
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,public AS $$
 SELECT COALESCE((SELECT p.website_auth_required FROM public.projects p
 JOIN public.organizations o ON o.id=p.organization_id
 WHERE p.id=p_id AND p.status <> 'archived' AND o.status='active'),true)
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION jarvis_project_site_requires_auth(text) FROM PUBLIC;
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN
  GRANT EXECUTE ON FUNCTION jarvis_project_site_requires_auth(text) TO jarvis;
 END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Project access migrations require a forward fix'; END $$;
-- +goose StatementEnd
