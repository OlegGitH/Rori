-- +goose NO TRANSACTION
-- +goose Up
-- Online indexes for tenant-scoped keyset traversal; application writes remain available.
CREATE INDEX CONCURRENTLY projects_history_page ON projects (organization_id,created_at DESC,id DESC);
CREATE INDEX CONCURRENTLY objectives_history_page ON objectives (organization_id,created_at DESC,id DESC);
CREATE INDEX CONCURRENTLY work_items_history_page ON work_items (organization_id,created_at DESC,id DESC);
CREATE INDEX CONCURRENTLY sessions_history_page ON sessions (organization_id,created_at DESC,id DESC);
CREATE INDEX CONCURRENTLY runs_history_page ON runs (organization_id,created_at DESC,id DESC);
CREATE INDEX CONCURRENTLY jobs_history_page ON jobs (organization_id,created_at DESC,id DESC);
CREATE INDEX CONCURRENTLY results_history_page ON results (organization_id,created_at DESC,id DESC);
CREATE INDEX CONCURRENTLY evidence_history_page ON evidence (organization_id,created_at DESC,id DESC);
CREATE INDEX CONCURRENTLY artifacts_history_page ON artifacts (organization_id,created_at DESC,id DESC);
CREATE INDEX CONCURRENTLY decisions_history_page ON decisions (organization_id,created_at DESC,id DESC);
CREATE INDEX CONCURRENTLY approvals_history_page ON approvals (organization_id,created_at DESC,id DESC);
CREATE INDEX CONCURRENTLY devices_history_page ON devices (organization_id,created_at DESC,id DESC);
CREATE INDEX CONCURRENTLY device_jobs_history_page ON device_jobs (organization_id,created_at DESC,id DESC);
CREATE INDEX CONCURRENTLY device_receipts_history_page ON device_receipts (organization_id,created_at DESC,id DESC);
CREATE INDEX CONCURRENTLY events_history_page ON events (organization_id,created_at DESC,id DESC);

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Forward-only migration: do not remove history indexes as an application rollback'; END $$;
-- +goose StatementEnd
