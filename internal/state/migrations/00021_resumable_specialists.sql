-- +goose Up
-- A tool-using specialist may wait for a device or a human approval between
-- checkpointed turns.
ALTER TABLE jobs DROP CONSTRAINT jobs_status_check;
ALTER TABLE jobs ADD CONSTRAINT jobs_status_check CHECK (status IN ('queued','running','waiting','completed','failed','canceled'));

-- A continuation job resumes the saved progress of a failed job.
ALTER TABLE jobs ADD COLUMN resumes_job_id text;
ALTER TABLE jobs ADD CONSTRAINT jobs_resumes_tenant_fk FOREIGN KEY (organization_id,resumes_job_id) REFERENCES jobs(organization_id,id);
CREATE UNIQUE INDEX jobs_one_continuation ON jobs(organization_id,resumes_job_id) WHERE resumes_job_id IS NOT NULL;

-- Device observations returned through the signed device protocol are
-- distinguishable from model-authored claims.
ALTER TABLE evidence DROP CONSTRAINT evidence_kind_check;
ALTER TABLE evidence ADD CONSTRAINT evidence_kind_check CHECK (
  kind IN ('supplied','unverified_model_knowledge','provider_retrieved_unverified','tool_observed')
);

-- fallback_index selects the frozen model route (primary first, then the
-- run's configured fallbacks) used by the next attempt and, once completed,
-- identifies the route that produced the saved response.
ALTER TABLE generations ADD COLUMN fallback_index integer NOT NULL DEFAULT 0 CHECK (fallback_index BETWEEN 0 AND 8);

-- +goose Down
ALTER TABLE generations DROP COLUMN fallback_index;
UPDATE evidence SET kind='supplied' WHERE kind='tool_observed';
ALTER TABLE evidence DROP CONSTRAINT evidence_kind_check;
ALTER TABLE evidence ADD CONSTRAINT evidence_kind_check CHECK (
  kind IN ('supplied','unverified_model_knowledge','provider_retrieved_unverified')
);
DROP INDEX jobs_one_continuation;
ALTER TABLE jobs DROP CONSTRAINT jobs_resumes_tenant_fk;
ALTER TABLE jobs DROP COLUMN resumes_job_id;
UPDATE jobs SET status='running' WHERE status='waiting';
ALTER TABLE jobs DROP CONSTRAINT jobs_status_check;
ALTER TABLE jobs ADD CONSTRAINT jobs_status_check CHECK (status IN ('queued','running','completed','failed','canceled'));
