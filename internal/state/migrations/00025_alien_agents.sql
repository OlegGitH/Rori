-- +goose Up
CREATE TABLE alien_agents (
 id text PRIMARY KEY,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS ('ALN-'||lpad(number::text,6,'0')) STORED UNIQUE,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 name text NOT NULL, provider text NOT NULL, runtime text NOT NULL, model text NOT NULL DEFAULT '',
 status text NOT NULL DEFAULT 'active' CHECK(status IN ('active','suspended','revoked')),
 max_concurrency integer NOT NULL CHECK(max_concurrency BETWEEN 1 AND 8),
 created_by text NOT NULL REFERENCES users, created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,id)
);
CREATE TABLE alien_agent_projects (
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 agent_id text NOT NULL, project_id text NOT NULL,
 PRIMARY KEY(organization_id,agent_id,project_id),
 FOREIGN KEY(organization_id,agent_id) REFERENCES alien_agents(organization_id,id),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id)
);
CREATE TABLE alien_tokens (
 id text PRIMARY KEY, organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 agent_id text NOT NULL, token_hash bytea NOT NULL UNIQUE, expires_at timestamptz NOT NULL,
 revoked_at timestamptz, created_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(organization_id,agent_id) REFERENCES alien_agents(organization_id,id), UNIQUE(organization_id,id)
);
CREATE TABLE alien_tasks (
 id text PRIMARY KEY, number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS ('ALT-'||lpad(number::text,6,'0')) STORED UNIQUE,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 agent_id text NOT NULL, project_id text NOT NULL, work_id text,
 title text NOT NULL, instructions text NOT NULL, criteria jsonb NOT NULL, collaborators jsonb NOT NULL,
 context jsonb NOT NULL, status text NOT NULL DEFAULT 'queued' CHECK(status IN ('queued','running','awaiting_review','accepted','canceled')),
 operation_key text NOT NULL, request_hash text NOT NULL,
 lease_token text, lease_until timestamptz, credential_id text,
 created_by text NOT NULL REFERENCES users, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,id), UNIQUE(organization_id,operation_key),
 FOREIGN KEY(organization_id,agent_id) REFERENCES alien_agents(organization_id,id),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id),
 FOREIGN KEY(organization_id,work_id) REFERENCES work_items(organization_id,id),
 FOREIGN KEY(organization_id,credential_id) REFERENCES alien_tokens(organization_id,id)
);
CREATE INDEX alien_task_queue ON alien_tasks(organization_id,agent_id,status);
CREATE TABLE alien_entries (
 id text PRIMARY KEY, organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 task_id text NOT NULL, kind text NOT NULL CHECK(kind IN ('checkpoint','report','review')),
 operation_key text NOT NULL, request_hash text NOT NULL, payload jsonb NOT NULL,
 actor text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(organization_id,task_id,operation_key),
 FOREIGN KEY(organization_id,task_id) REFERENCES alien_tasks(organization_id,id)
);
CREATE INDEX alien_entry_history ON alien_entries(organization_id,task_id,created_at);
CREATE TRIGGER immutable_alien_entries BEFORE UPDATE OR DELETE OR TRUNCATE ON alien_entries
FOR EACH STATEMENT EXECUTE FUNCTION reject_audit_mutation();
-- +goose StatementBegin
DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['alien_agents','alien_agent_projects','alien_tokens','alien_tasks','alien_entries'] LOOP
  EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',t);
  EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',t);
  EXECUTE format('CREATE POLICY organization_isolation ON %I USING (organization_id=jarvis_current_organization()) WITH CHECK (organization_id=jarvis_current_organization())',t);
 END LOOP;
END $$;
-- +goose StatementEnd
-- Authenticate only the hash, before an organization context exists. No arbitrary lookup or bypass API.
-- +goose StatementBegin
CREATE FUNCTION jarvis_authenticate_alien(p_hash bytea)
RETURNS TABLE(organization_id text, agent_id text, credential_id text)
LANGUAGE sql SECURITY DEFINER SET search_path=public,pg_temp AS $$
 SELECT a.organization_id,a.id,t.id FROM alien_tokens t
 JOIN alien_agents a ON a.organization_id=t.organization_id AND a.id=t.agent_id
 JOIN organizations o ON o.id=a.organization_id
 JOIN users u ON u.id=a.created_by
 JOIN organization_memberships m ON m.user_id=u.id AND m.organization_id=a.organization_id
 WHERE t.token_hash=p_hash AND t.revoked_at IS NULL AND t.expires_at>now()
 AND a.status='active' AND o.status='active' AND u.status='active' AND m.status='active' AND m.role='admin'
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION jarvis_authenticate_alien(bytea) FROM PUBLIC;
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Alien Agent migration is forward-only; apply a forward fix.'; END $$;
-- +goose StatementEnd
