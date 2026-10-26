-- +goose Up
CREATE SEQUENCE science_reference_seq;
CREATE TABLE science_records (
 id uuid PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 project_id text NOT NULL,
 ref text NOT NULL UNIQUE DEFAULT ('SCI-'||lpad(nextval('science_reference_seq')::text,6,'0')),
 kind text NOT NULL, title text NOT NULL CHECK(length(title) BETWEEN 1 AND 256),
 status text NOT NULL, data jsonb NOT NULL CHECK(jsonb_typeof(data)='object'),
 origin text NOT NULL CHECK(origin IN ('seed','user','fixture','import')),
 version integer NOT NULL DEFAULT 1 CHECK(version>0),
 method_locked_at timestamptz, method_hash text,
 actor text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(), archived_at timestamptz,
 UNIQUE(organization_id,project_id,id),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id)
);
CREATE INDEX science_project_kind ON science_records(organization_id,project_id,kind,created_at DESC);
CREATE TABLE science_versions (
 id uuid PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization(), project_id text NOT NULL,
 record_id uuid NOT NULL, version integer NOT NULL,
 operation_key text NOT NULL, request_hash text NOT NULL, snapshot jsonb NOT NULL,
 actor text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(record_id,version), UNIQUE(organization_id,project_id,operation_key),
 FOREIGN KEY(organization_id,project_id,record_id) REFERENCES science_records(organization_id,project_id,id)
);
CREATE TABLE science_relations (
 id uuid PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization(), project_id text NOT NULL,
 source_id uuid NOT NULL, target_id uuid NOT NULL,
 relation text NOT NULL, note text NOT NULL DEFAULT '', actor text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(), archived_at timestamptz,
 FOREIGN KEY(organization_id,project_id,source_id) REFERENCES science_records(organization_id,project_id,id),
 FOREIGN KEY(organization_id,project_id,target_id) REFERENCES science_records(organization_id,project_id,id),
 UNIQUE(organization_id,project_id,source_id,target_id,relation),CHECK(source_id<>target_id)
);
CREATE TABLE science_trials (
 id uuid PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization(), project_id text NOT NULL,
 run_id uuid NOT NULL, ordinal integer NOT NULL CHECK(ordinal>=0), data jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(), UNIQUE(run_id,ordinal),
 FOREIGN KEY(organization_id,project_id,run_id) REFERENCES science_records(organization_id,project_id,id)
);
-- +goose StatementBegin
CREATE FUNCTION protect_science_method() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.method_locked_at IS NOT NULL AND (NEW.data IS DISTINCT FROM OLD.data OR NEW.title IS DISTINCT FROM OLD.title OR NEW.method_hash IS DISTINCT FROM OLD.method_hash OR NEW.method_locked_at IS DISTINCT FROM OLD.method_locked_at) THEN
  RAISE EXCEPTION 'Confirmatory method is locked; create a new protocol';
 END IF;
 IF (OLD.kind='notebook' OR OLD.origin='fixture') AND (NEW.data IS DISTINCT FROM OLD.data OR NEW.title IS DISTINCT FROM OLD.title) THEN
  RAISE EXCEPTION 'Notebook predictions are immutable; append a follow-up';
 END IF;
 IF NEW.kind IS DISTINCT FROM OLD.kind OR NEW.origin IS DISTINCT FROM OLD.origin OR NEW.organization_id IS DISTINCT FROM OLD.organization_id OR NEW.project_id IS DISTINCT FROM OLD.project_id THEN
  RAISE EXCEPTION 'Research record identity is immutable';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER science_method_guard BEFORE UPDATE ON science_records FOR EACH ROW EXECUTE FUNCTION protect_science_method();
CREATE TRIGGER immutable_science_versions BEFORE UPDATE OR DELETE OR TRUNCATE ON science_versions FOR EACH STATEMENT EXECUTE FUNCTION reject_audit_mutation();
CREATE TRIGGER immutable_science_trials BEFORE UPDATE OR DELETE OR TRUNCATE ON science_trials FOR EACH STATEMENT EXECUTE FUNCTION reject_audit_mutation();
-- +goose StatementBegin
DO $$ DECLARE item text; BEGIN
 FOREACH item IN ARRAY ARRAY['science_records','science_versions','science_relations','science_trials'] LOOP
  EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',item);
  EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',item);
  EXECUTE format('CREATE POLICY organization_isolation ON %I USING(organization_id=jarvis_current_organization()) WITH CHECK(organization_id=jarvis_current_organization())',item);
 END LOOP;
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN
  GRANT SELECT,INSERT,UPDATE ON science_records,science_relations TO jarvis;
  GRANT SELECT,INSERT ON science_versions,science_trials TO jarvis;
  GRANT USAGE,SELECT ON SEQUENCE science_reference_seq TO jarvis;
 END IF;
END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Scientific records are versioned; use a forward fix.'; END $$;
-- +goose StatementEnd
