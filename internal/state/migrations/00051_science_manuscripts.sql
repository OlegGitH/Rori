-- +goose Up
-- Research articles, versioned project files, a BibTeX bibliography and PDF
-- builds for Citizen Scientist Lab. Revisions, file versions and builds are
-- append-only, so an exported article can always be traced to exact inputs.
CREATE SEQUENCE science_article_seq;
CREATE TABLE science_articles (
 id uuid PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 project_id text NOT NULL,
 ref text NOT NULL UNIQUE DEFAULT ('ART-'||lpad(nextval('science_article_seq')::text,4,'0')),
 title text NOT NULL CHECK(length(title) BETWEEN 1 AND 300),
 format text NOT NULL CHECK(format IN ('markdown','latex')),
 status text NOT NULL DEFAULT 'draft' CHECK(status IN ('draft','review','ready','submitted','published','withdrawn')),
 abstract text NOT NULL DEFAULT '' CHECK(length(abstract)<=10000),
 authors jsonb NOT NULL DEFAULT '[]' CHECK(jsonb_typeof(authors)='array'),
 keywords jsonb NOT NULL DEFAULT '[]' CHECK(jsonb_typeof(keywords)='array'),
 attachments jsonb NOT NULL DEFAULT '[]' CHECK(jsonb_typeof(attachments)='array'),
 body text NOT NULL DEFAULT '' CHECK(octet_length(body)<=1048576),
 engine text NOT NULL DEFAULT 'pdflatex' CHECK(engine IN ('pdflatex','xelatex')),
 study_id uuid, publication_id uuid,
 version integer NOT NULL DEFAULT 1 CHECK(version>0),
 revision integer NOT NULL DEFAULT 0 CHECK(revision>=0),
 create_key text NOT NULL, operation_key text NOT NULL, request_hash text NOT NULL,
 actor text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(), archived_at timestamptz,
 UNIQUE(organization_id,project_id,id), UNIQUE(organization_id,project_id,create_key),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id),
 FOREIGN KEY(organization_id,project_id,study_id) REFERENCES science_records(organization_id,project_id,id),
 FOREIGN KEY(organization_id,project_id,publication_id) REFERENCES science_records(organization_id,project_id,id)
);
CREATE INDEX science_articles_project ON science_articles(organization_id,project_id,updated_at DESC);
CREATE TABLE science_article_revisions (
 id uuid PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization(), project_id text NOT NULL,
 article_id uuid NOT NULL, number integer NOT NULL CHECK(number>0),
 title text NOT NULL, format text NOT NULL, abstract text NOT NULL, authors jsonb NOT NULL, keywords jsonb NOT NULL, attachments jsonb NOT NULL, engine text NOT NULL,
 body text NOT NULL, body_sha256 text NOT NULL CHECK(body_sha256 ~ '^[0-9a-f]{64}$'),
 bibliography jsonb NOT NULL CHECK(jsonb_typeof(bibliography)='array'),
 files jsonb NOT NULL CHECK(jsonb_typeof(files)='array'),
 diagnostics jsonb NOT NULL CHECK(jsonb_typeof(diagnostics)='array'),
 content_sha256 text NOT NULL CHECK(content_sha256 ~ '^[0-9a-f]{64}$'),
 message text NOT NULL DEFAULT '' CHECK(length(message)<=500),
 operation_key text NOT NULL, actor text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(article_id,number), UNIQUE(organization_id,project_id,operation_key), UNIQUE(organization_id,project_id,id),
 FOREIGN KEY(organization_id,project_id,article_id) REFERENCES science_articles(organization_id,project_id,id)
);
CREATE TABLE science_files (
 id uuid PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 project_id text NOT NULL,
 path text NOT NULL CHECK(length(path) BETWEEN 1 AND 200 AND path ~ '^[A-Za-z0-9_][A-Za-z0-9._/-]*$' AND path !~ '(^|/)\.' AND path !~ '\.\.' AND path !~ '//' AND path !~ '/$'),
 description text NOT NULL DEFAULT '' CHECK(length(description)<=2000),
 version integer NOT NULL DEFAULT 0 CHECK(version>=0),
 actor text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(), archived_at timestamptz,
 UNIQUE(organization_id,project_id,path), UNIQUE(organization_id,project_id,id),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id)
);
CREATE TABLE science_file_versions (
 id uuid PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization(), project_id text NOT NULL,
 file_id uuid NOT NULL, number integer NOT NULL CHECK(number>0),
 sha256 text NOT NULL CHECK(sha256 ~ '^[0-9a-f]{64}$'),
 bytes bigint NOT NULL CHECK(bytes BETWEEN 0 AND 26214400),
 media_type text NOT NULL CHECK(length(media_type)<=100 AND media_type ~ '^[a-z0-9.+-]+/[a-z0-9.+-]+$'),
 content bytea NOT NULL CHECK(octet_length(content)=bytes),
 note text NOT NULL DEFAULT '' CHECK(length(note)<=500),
 operation_key text NOT NULL, actor text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(file_id,number), UNIQUE(organization_id,project_id,operation_key), UNIQUE(organization_id,project_id,id),
 FOREIGN KEY(organization_id,project_id,file_id) REFERENCES science_files(organization_id,project_id,id)
);
CREATE INDEX science_file_versions_project ON science_file_versions(organization_id,project_id);
CREATE TABLE science_bibliography (
 id uuid PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 project_id text NOT NULL,
 cite_key text NOT NULL CHECK(cite_key ~ '^[A-Za-z0-9_][A-Za-z0-9_:.+/-]{0,79}$'),
 entry_type text NOT NULL CHECK(entry_type ~ '^[a-z]{1,30}$'),
 fields jsonb NOT NULL CHECK(jsonb_typeof(fields)='object'),
 paper_id uuid,
 doi_status text NOT NULL DEFAULT 'unchecked' CHECK(doi_status IN ('unchecked','verified','mismatch','not_found')),
 doi_checked_at timestamptz, doi_record jsonb,
 version integer NOT NULL DEFAULT 1 CHECK(version>0),
 actor text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(), archived_at timestamptz,
 UNIQUE(organization_id,project_id,cite_key), UNIQUE(organization_id,project_id,id),
 FOREIGN KEY(organization_id,project_id) REFERENCES projects(organization_id,id),
 FOREIGN KEY(organization_id,project_id,paper_id) REFERENCES science_records(organization_id,project_id,id)
);
CREATE TABLE science_article_builds (
 id uuid PRIMARY KEY,
 organization_id text NOT NULL DEFAULT jarvis_current_organization(), project_id text NOT NULL,
 article_id uuid NOT NULL, revision integer CHECK(revision>0),
 status text NOT NULL CHECK(status IN ('succeeded','failed')),
 builder text NOT NULL CHECK(builder IN ('latexmk','tectonic')), engine text NOT NULL,
 source_sha256 text NOT NULL CHECK(source_sha256 ~ '^[0-9a-f]{64}$'),
 pdf bytea, pdf_sha256 text CHECK(pdf_sha256 ~ '^[0-9a-f]{64}$'), pdf_bytes integer,
 log text NOT NULL DEFAULT '' CHECK(length(log)<=40000),
 duration_ms integer NOT NULL CHECK(duration_ms>=0),
 actor text NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 CHECK((status='succeeded')=(pdf_sha256 IS NOT NULL)),
 UNIQUE(organization_id,project_id,id),
 FOREIGN KEY(organization_id,project_id,article_id) REFERENCES science_articles(organization_id,project_id,id)
);
CREATE INDEX science_article_builds_article ON science_article_builds(organization_id,project_id,article_id,created_at DESC);
-- +goose StatementBegin
CREATE FUNCTION protect_science_article() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF (NEW.organization_id,NEW.project_id,NEW.ref,NEW.format,NEW.create_key,NEW.created_at) IS DISTINCT FROM (OLD.organization_id,OLD.project_id,OLD.ref,OLD.format,OLD.create_key,OLD.created_at) THEN
  RAISE EXCEPTION 'Article identity and format are immutable; create a new article';
 END IF;
 IF NEW.revision < OLD.revision THEN
  RAISE EXCEPTION 'Article revisions only move forward';
 END IF;
 RETURN NEW;
END $$;
CREATE FUNCTION protect_science_file() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF (NEW.organization_id,NEW.project_id,NEW.path,NEW.created_at) IS DISTINCT FROM (OLD.organization_id,OLD.project_id,OLD.path,OLD.created_at) OR NEW.version < OLD.version THEN
  RAISE EXCEPTION 'File paths are immutable and versions only move forward';
 END IF;
 RETURN NEW;
END $$;
-- Draft preview PDFs may be released to bound storage; every other column of a
-- build, and every revision build, is permanent.
CREATE FUNCTION protect_science_build() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP <> 'UPDATE' OR OLD.revision IS NOT NULL OR NEW.pdf IS NOT NULL OR
  (NEW.id,NEW.organization_id,NEW.project_id,NEW.article_id,NEW.revision,NEW.status,NEW.builder,NEW.engine,NEW.source_sha256,NEW.pdf_sha256,NEW.pdf_bytes,NEW.log,NEW.duration_ms,NEW.actor,NEW.created_at)
  IS DISTINCT FROM (OLD.id,OLD.organization_id,OLD.project_id,OLD.article_id,OLD.revision,OLD.status,OLD.builder,OLD.engine,OLD.source_sha256,OLD.pdf_sha256,OLD.pdf_bytes,OLD.log,OLD.duration_ms,OLD.actor,OLD.created_at) THEN
  RAISE EXCEPTION 'Build records are append-only; only a draft preview PDF may be released';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER science_article_guard BEFORE UPDATE ON science_articles FOR EACH ROW EXECUTE FUNCTION protect_science_article();
CREATE TRIGGER science_file_guard BEFORE UPDATE ON science_files FOR EACH ROW EXECUTE FUNCTION protect_science_file();
CREATE TRIGGER science_build_guard BEFORE UPDATE OR DELETE ON science_article_builds FOR EACH ROW EXECUTE FUNCTION protect_science_build();
CREATE TRIGGER science_build_truncate BEFORE TRUNCATE ON science_article_builds FOR EACH STATEMENT EXECUTE FUNCTION reject_audit_mutation();
CREATE TRIGGER immutable_science_revisions BEFORE UPDATE OR DELETE OR TRUNCATE ON science_article_revisions FOR EACH STATEMENT EXECUTE FUNCTION reject_audit_mutation();
CREATE TRIGGER immutable_science_file_versions BEFORE UPDATE OR DELETE OR TRUNCATE ON science_file_versions FOR EACH STATEMENT EXECUTE FUNCTION reject_audit_mutation();
-- +goose StatementBegin
DO $$ DECLARE item text; BEGIN
 FOREACH item IN ARRAY ARRAY['science_articles','science_article_revisions','science_files','science_file_versions','science_bibliography','science_article_builds'] LOOP
  EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',item);
  EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',item);
  EXECUTE format('CREATE POLICY organization_isolation ON %I USING(organization_id=jarvis_current_organization()) WITH CHECK(organization_id=jarvis_current_organization())',item);
 END LOOP;
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN
  GRANT SELECT,INSERT,UPDATE ON science_articles,science_files,science_bibliography,science_article_builds TO jarvis;
  GRANT SELECT,INSERT ON science_article_revisions,science_file_versions TO jarvis;
  GRANT USAGE,SELECT ON SEQUENCE science_article_seq TO jarvis;
 END IF;
END $$;
-- +goose StatementEnd
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Article revisions, file versions and builds are append-only; use a forward fix.'; END $$;
-- +goose StatementEnd
