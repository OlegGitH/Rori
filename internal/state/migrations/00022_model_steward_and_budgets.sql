-- +goose Up
-- Every attempt records the route it used and what it cost. reserved_* holds
-- the estimate of an attempt in flight, so concurrent calls cannot overrun a
-- budget between their admission and their completion.
ALTER TABLE job_attempts
 ADD COLUMN model_ref text NOT NULL DEFAULT '',
 ADD COLUMN cost_usd numeric(14,6) NOT NULL DEFAULT 0 CHECK (cost_usd >= 0),
 ADD COLUMN cost_estimated boolean NOT NULL DEFAULT false,
 ADD COLUMN reserved_usd numeric(14,6) NOT NULL DEFAULT 0 CHECK (reserved_usd >= 0),
 ADD COLUMN reserved_tokens bigint NOT NULL DEFAULT 0 CHECK (reserved_tokens >= 0);
CREATE INDEX job_attempts_spend ON job_attempts(organization_id,created_at);
CREATE INDEX job_attempts_run_spend ON job_attempts(run_id);

-- The route of a job's latest completed generation; the steward attributes
-- critic scores to it.
ALTER TABLE jobs ADD COLUMN model_ref text NOT NULL DEFAULT '';
CREATE INDEX jobs_parent ON jobs(parent_job_id) WHERE parent_job_id IS NOT NULL;

-- Run limits are copied from the organization budget at submission and may be
-- raised by an operator while the run waits.
ALTER TABLE runs
 ADD COLUMN budget_usd numeric(12,4) CHECK (budget_usd > 0),
 ADD COLUMN budget_tokens bigint CHECK (budget_tokens > 0);

CREATE TABLE organization_budgets (
 organization_id text PRIMARY KEY DEFAULT jarvis_current_organization() REFERENCES organizations,
 run_usd numeric(12,4) CHECK (run_usd > 0),
 run_tokens bigint CHECK (run_tokens > 0),
 daily_usd numeric(12,4) CHECK (daily_usd > 0),
 monthly_usd numeric(12,4) CHECK (monthly_usd > 0),
 provider_monthly_usd jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(provider_monthly_usd)='object'),
 exploration_rate numeric(4,3) NOT NULL DEFAULT 0.10 CHECK (exploration_rate BETWEEN 0 AND 0.5),
 alerts jsonb NOT NULL DEFAULT '{}',
 updated_by text NOT NULL DEFAULT 'system',
 updated_at timestamptz NOT NULL DEFAULT now()
);

-- What the organization knows about a route: price (built-in or operator),
-- operator mode, and the steward's latest status and statistics.
CREATE TABLE model_profiles (
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 reference text NOT NULL CHECK (length(reference) BETWEEN 3 AND 200),
 provider text NOT NULL,
 model text NOT NULL,
 input_usd_per_m numeric(12,4) CHECK (input_usd_per_m >= 0),
 output_usd_per_m numeric(12,4) CHECK (output_usd_per_m >= 0),
 price_source text NOT NULL DEFAULT 'unknown' CHECK (price_source IN ('builtin','operator','unknown')),
 function_tools boolean NOT NULL DEFAULT false,
 mode text NOT NULL DEFAULT 'auto' CHECK (mode IN ('auto','preferred','disabled')),
 status text NOT NULL DEFAULT 'unknown' CHECK (status IN ('unknown','available','degraded','exhausted','unavailable')),
 status_reason text NOT NULL DEFAULT '',
 status_changed_at timestamptz,
 last_probe_at timestamptz,
 last_probe_ok boolean,
 stats jsonb NOT NULL DEFAULT '{}',
 -- observed_at is written only by steward cycles; it doubles as the worker's
 -- heartbeat in the readiness check.
 observed_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (organization_id,reference)
);

-- Published routing policies are immutable; a change is a new version.
CREATE TABLE model_policies (
 organization_id text NOT NULL DEFAULT jarvis_current_organization() REFERENCES organizations,
 version bigint NOT NULL CHECK (version > 0),
 policy jsonb NOT NULL,
 rationale jsonb NOT NULL,
 digest text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (organization_id,version)
);
-- +goose StatementBegin
CREATE FUNCTION reject_policy_mutation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'published model policies are immutable'; END $$;
-- +goose StatementEnd
CREATE TRIGGER immutable_model_policies BEFORE UPDATE OR DELETE ON model_policies
 FOR EACH ROW EXECUTE FUNCTION reject_policy_mutation();

-- +goose StatementBegin
DO $$
DECLARE table_name text;
BEGIN
 FOREACH table_name IN ARRAY ARRAY['organization_budgets','model_profiles','model_policies'] LOOP
  EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', table_name);
  EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', table_name);
  EXECUTE format('CREATE POLICY organization_isolation ON %I USING (organization_id=jarvis_current_organization()) WITH CHECK (organization_id=jarvis_current_organization())', table_name);
 END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE model_policies;
DROP FUNCTION reject_policy_mutation();
DROP TABLE model_profiles;
DROP TABLE organization_budgets;
ALTER TABLE runs DROP COLUMN budget_tokens, DROP COLUMN budget_usd;
DROP INDEX jobs_parent;
ALTER TABLE jobs DROP COLUMN model_ref;
DROP INDEX job_attempts_run_spend;
DROP INDEX job_attempts_spend;
ALTER TABLE job_attempts DROP COLUMN reserved_tokens, DROP COLUMN reserved_usd, DROP COLUMN cost_estimated, DROP COLUMN cost_usd, DROP COLUMN model_ref;
