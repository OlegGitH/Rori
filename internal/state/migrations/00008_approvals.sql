-- +goose Up
CREATE TABLE approvals (
 id text PRIMARY KEY,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('APR', number)) STORED UNIQUE,
 requested_by text NOT NULL REFERENCES users,
 action text NOT NULL,
 resource_type text NOT NULL,
 resource_id text NOT NULL,
 proposal jsonb NOT NULL,
 proposal_hash text NOT NULL,
 operation_key text NOT NULL UNIQUE,
 policy text NOT NULL,
 risk_score integer NOT NULL CHECK(risk_score BETWEEN 0 AND 100),
 blast_radius text NOT NULL,
 justification text NOT NULL,
 status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','approved','denied')),
 decided_by text REFERENCES users,
 decided_at timestamptz,
 device_job_id text REFERENCES device_jobs,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX approvals_queue ON approvals(status,created_at DESC);

-- +goose StatementBegin
CREATE FUNCTION protect_approval_proposal() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF (NEW.action,NEW.resource_type,NEW.resource_id,NEW.proposal,NEW.proposal_hash,NEW.operation_key,NEW.policy)
    IS DISTINCT FROM
    (OLD.action,OLD.resource_type,OLD.resource_id,OLD.proposal,OLD.proposal_hash,OLD.operation_key,OLD.policy)
 THEN RAISE EXCEPTION 'approval proposal is immutable'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER immutable_approval_proposal BEFORE UPDATE ON approvals
FOR EACH ROW EXECUTE FUNCTION protect_approval_proposal();

-- +goose Down
DROP TABLE approvals;
DROP FUNCTION protect_approval_proposal();
