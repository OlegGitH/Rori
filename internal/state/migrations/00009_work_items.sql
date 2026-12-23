-- +goose Up
CREATE TABLE work_items (
 id text PRIMARY KEY,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 kind text NOT NULL CHECK(kind IN ('project','task','subtask','input')),
 ref text GENERATED ALWAYS AS ('WRK-' || lpad(number::text,6,'0')) STORED UNIQUE,
 title text NOT NULL,
 project_id text REFERENCES projects,
 parent_id text REFERENCES work_items,
 brief jsonb NOT NULL,
 prompt text NOT NULL,
 created_by text NOT NULL REFERENCES users,
 operation_key text NOT NULL UNIQUE,
 request_hash text NOT NULL,
 run_id text UNIQUE REFERENCES runs,
 created_at timestamptz NOT NULL DEFAULT now(),
 CHECK ((kind='subtask') = (parent_id IS NOT NULL))
);
CREATE INDEX work_items_project ON work_items(project_id,created_at DESC);
-- Saved briefs are snapshots; only the execution link can change.
-- +goose StatementBegin
CREATE FUNCTION protect_work_brief() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF (NEW.id,NEW.kind,NEW.title,NEW.project_id,NEW.parent_id,NEW.brief,NEW.prompt,NEW.created_by,NEW.operation_key,NEW.request_hash,NEW.created_at)
 IS DISTINCT FROM
 (OLD.id,OLD.kind,OLD.title,OLD.project_id,OLD.parent_id,OLD.brief,OLD.prompt,OLD.created_by,OLD.operation_key,OLD.request_hash,OLD.created_at)
 OR (OLD.run_id IS NOT NULL AND NEW.run_id IS DISTINCT FROM OLD.run_id)
 THEN RAISE EXCEPTION 'saved work brief is immutable'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER immutable_work_brief BEFORE UPDATE ON work_items FOR EACH ROW EXECUTE FUNCTION protect_work_brief();

-- +goose Down
DROP TABLE work_items;
DROP FUNCTION protect_work_brief();
