-- +goose Up
CREATE FUNCTION jarvis_ref(prefix text, n bigint) RETURNS text LANGUAGE sql IMMUTABLE
AS $$ SELECT prefix || '-' || lpad(n::text, greatest(3, length(n::text)), '0') $$;

CREATE TABLE users (id text PRIMARY KEY, name text NOT NULL);
INSERT INTO users VALUES ('owner', 'Owner');
CREATE TABLE projects (
 id text PRIMARY KEY, number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('PRJ', number)) STORED UNIQUE,
 owner_id text NOT NULL DEFAULT 'owner' REFERENCES users,
 title text NOT NULL CHECK (length(btrim(title)) > 0), description text NOT NULL DEFAULT '',
 status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','completed','archived')),
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE objectives (
 id text PRIMARY KEY, number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('OBJ', number)) STORED UNIQUE,
 project_id text REFERENCES projects, title text NOT NULL CHECK(length(btrim(title)) > 0),
 description text NOT NULL DEFAULT '',
 status text NOT NULL DEFAULT 'active' CHECK(status IN ('active','completed','archived')),
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE sessions (
 id text PRIMARY KEY, title text NOT NULL DEFAULT '', owner_id text NOT NULL DEFAULT 'owner' REFERENCES users,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE runs (
 id text PRIMARY KEY, session_id text NOT NULL REFERENCES sessions,
 project_id text REFERENCES projects, objective_id text REFERENCES objectives,
 status text NOT NULL CHECK(status IN ('queued','running','cancel_requested','completed','failed','canceled')),
 message text NOT NULL, answer text NOT NULL DEFAULT '', error text NOT NULL DEFAULT '',
 config jsonb NOT NULL, initial_input jsonb NOT NULL,
 idempotency_key text NOT NULL UNIQUE, request_hash text NOT NULL,
 workflow_id text NOT NULL UNIQUE, event_seq bigint NOT NULL DEFAULT 0,
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX one_active_run ON runs(session_id) WHERE status IN ('queued','running','cancel_requested');
CREATE TABLE messages (
 id text PRIMARY KEY, session_id text NOT NULL REFERENCES sessions, run_id text NOT NULL REFERENCES runs,
 role text NOT NULL CHECK(role IN ('user','assistant')), content text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(), UNIQUE(run_id,role)
);
CREATE TABLE jobs (
 id text PRIMARY KEY, number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('JOB', number)) STORED UNIQUE,
 run_id text NOT NULL REFERENCES runs, step text NOT NULL, parent_job_id text REFERENCES jobs,
 project_id text REFERENCES projects, objective_id text REFERENCES objectives,
 objective text NOT NULL, context text NOT NULL, assigned_role text NOT NULL CHECK(assigned_role IN ('research','engineering','critic')),
 status text NOT NULL CHECK(status IN ('queued','running','completed','failed','canceled')),
 priority integer NOT NULL DEFAULT 0, success_criteria jsonb NOT NULL, allowed_tools jsonb NOT NULL DEFAULT '[]',
 error text NOT NULL DEFAULT '', created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(run_id,step)
);
CREATE TABLE generations (
 run_id text NOT NULL REFERENCES runs, step text NOT NULL, job_id text REFERENCES jobs,
 role text NOT NULL, request jsonb NOT NULL, response jsonb,
 status text NOT NULL CHECK(status IN ('pending','completed','failed')),
 attempts integer NOT NULL DEFAULT 0 CHECK(attempts BETWEEN 0 AND 3), error text NOT NULL DEFAULT '',
 attempt_token text, attempt_deadline timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(run_id,step)
);
CREATE TABLE job_attempts (
 id text PRIMARY KEY, run_id text NOT NULL REFERENCES runs, step text NOT NULL, job_id text REFERENCES jobs,
 attempt integer NOT NULL, status text NOT NULL CHECK(status IN ('running','completed','failed','interrupted')),
 error text NOT NULL DEFAULT '', response_id text, input_tokens integer, output_tokens integer,
 created_at timestamptz NOT NULL DEFAULT now(), finished_at timestamptz,
 UNIQUE(run_id,step,attempt), FOREIGN KEY(run_id,step) REFERENCES generations
);
CREATE TABLE results (
 id text PRIMARY KEY, job_id text NOT NULL UNIQUE REFERENCES jobs, report jsonb NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE evidence (
 id text PRIMARY KEY, result_id text NOT NULL REFERENCES results,
 kind text NOT NULL CHECK(kind IN ('supplied','unverified_model_knowledge')),
 content text NOT NULL, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE artifacts (
 id text PRIMARY KEY, run_id text NOT NULL REFERENCES runs, job_id text UNIQUE REFERENCES jobs,
 kind text NOT NULL CHECK(kind IN ('report','answer')), content text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(), UNIQUE(run_id,kind,job_id)
);
CREATE UNIQUE INDEX one_answer ON artifacts(run_id) WHERE kind='answer';
CREATE TABLE tool_outputs (
 run_id text NOT NULL REFERENCES runs, step text NOT NULL, call_id text NOT NULL,
 output text NOT NULL, PRIMARY KEY(run_id,step), UNIQUE(run_id,call_id)
);
CREATE TABLE decisions (
 id text PRIMARY KEY, number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('ADR', number)) STORED UNIQUE,
 project_id text REFERENCES projects, run_id text REFERENCES runs, operation_key text UNIQUE,
 title text NOT NULL, recommendation text NOT NULL, rationale text NOT NULL,
 status text NOT NULL DEFAULT 'proposed' CHECK(status IN ('proposed','accepted','rejected','superseded')),
 supersedes_id text REFERENCES decisions, accepted_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE decision_evidence (decision_id text REFERENCES decisions, evidence_id text REFERENCES evidence, PRIMARY KEY(decision_id,evidence_id));
CREATE TABLE decision_results (decision_id text REFERENCES decisions, result_id text REFERENCES results, PRIMARY KEY(decision_id,result_id));
CREATE TABLE events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, run_id text REFERENCES runs, seq bigint,
 actor text NOT NULL, type text NOT NULL, record_id text NOT NULL,
 outcome text NOT NULL CHECK(outcome IN ('succeeded','failed','canceled','requested')),
 data jsonb NOT NULL DEFAULT '{}',
 created_at timestamptz NOT NULL DEFAULT now(), UNIQUE(run_id,seq)
);
CREATE TABLE outbox (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, run_id text NOT NULL REFERENCES runs,
 command text NOT NULL CHECK(command IN ('start','cancel')), delivered_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(), UNIQUE(run_id,command)
);
CREATE INDEX jobs_run ON jobs(run_id,created_at);
CREATE INDEX runs_session ON runs(session_id,created_at);
CREATE INDEX messages_session ON messages(session_id,created_at);
CREATE INDEX decisions_project ON decisions(project_id,status);
CREATE INDEX outbox_pending ON outbox(id) WHERE delivered_at IS NULL;

-- +goose StatementBegin
CREATE FUNCTION reject_audit_mutation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'audit events are append-only'; END $$;
-- +goose StatementEnd
CREATE TRIGGER immutable_events BEFORE UPDATE OR DELETE OR TRUNCATE ON events
FOR EACH STATEMENT EXECUTE FUNCTION reject_audit_mutation();
-- +goose StatementBegin
CREATE FUNCTION protect_decision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.status IN ('accepted','superseded') AND
   (NEW.title,NEW.recommendation,NEW.rationale,NEW.project_id,NEW.supersedes_id)
   IS DISTINCT FROM (OLD.title,OLD.recommendation,OLD.rationale,OLD.project_id,OLD.supersedes_id)
 THEN RAISE EXCEPTION 'accepted decision content is immutable'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER immutable_decision BEFORE UPDATE ON decisions FOR EACH ROW EXECUTE FUNCTION protect_decision();

-- +goose Down
DROP TABLE outbox, events, decision_results, decision_evidence, decisions, tool_outputs, artifacts, evidence, results, job_attempts, generations, jobs, messages, runs, sessions, objectives, projects, users;
DROP FUNCTION protect_decision(), reject_audit_mutation(), jarvis_ref(text,bigint);
