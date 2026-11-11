-- +goose Up
-- Every effect a specialist requests on a system outside Rori is journalled
-- before it is sent. 'completed' means the provider answered the call;
-- 'verified' means AgentReconcile confirmed the effect from provider evidence.
-- 'unknown' means the request may have been applied and must not be repeated
-- blindly.
CREATE TABLE external_actions (
 id text PRIMARY KEY,
 number bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 ref text GENERATED ALWAYS AS (jarvis_ref('ACT', number)) STORED UNIQUE,
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 run_id text NOT NULL REFERENCES runs,
 job_ref text NOT NULL,
 operation_key text NOT NULL CHECK(length(operation_key) BETWEEN 1 AND 256),
 kind text NOT NULL CHECK(kind IN ('mcp','reconcile')),
 target text NOT NULL CHECK(length(target) BETWEEN 1 AND 400),
 request jsonb NOT NULL,
 request_hash text NOT NULL,
 status text NOT NULL DEFAULT 'requested' CHECK(status IN ('requested','dispatching','completed','verified','not_applied','unknown','failed','denied')),
 external_id text NOT NULL DEFAULT '',
 evidence jsonb NOT NULL DEFAULT '{}',
 detail text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(),
 dispatched_at timestamptz,
 settled_at timestamptz,
 UNIQUE(organization_id,operation_key)
);
CREATE INDEX external_actions_run ON external_actions(organization_id,run_id,created_at);
CREATE INDEX external_actions_open ON external_actions(organization_id,status,created_at DESC);

-- +goose StatementBegin
CREATE FUNCTION protect_external_action() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF (NEW.organization_id,NEW.run_id,NEW.job_ref,NEW.operation_key,NEW.kind,NEW.target,NEW.request,NEW.request_hash)
    IS DISTINCT FROM
    (OLD.organization_id,OLD.run_id,OLD.job_ref,OLD.operation_key,OLD.kind,OLD.target,OLD.request,OLD.request_hash)
 THEN RAISE EXCEPTION 'an external action request is immutable'; END IF;
 IF OLD.status NOT IN ('requested','dispatching') AND NEW.status IS DISTINCT FROM OLD.status
 THEN RAISE EXCEPTION 'a settled external action cannot change outcome'; END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER external_action_guard BEFORE UPDATE ON external_actions
FOR EACH ROW EXECUTE FUNCTION protect_external_action();

ALTER TABLE external_actions ENABLE ROW LEVEL SECURITY;
ALTER TABLE external_actions FORCE ROW LEVEL SECURITY;
CREATE POLICY organization_isolation ON external_actions USING(organization_id=jarvis_current_organization()) WITH CHECK(organization_id=jarvis_current_organization());
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM pg_roles WHERE rolname='jarvis') THEN
  GRANT SELECT,INSERT,UPDATE ON external_actions TO jarvis;
  GRANT USAGE,SELECT ON SEQUENCE external_actions_number_seq TO jarvis;
 END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'The external action journal is forward only; apply a forward fix.'; END $$;
-- +goose StatementEnd
