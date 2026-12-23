-- +goose Up
ALTER TABLE alien_runtime_task_budgets ADD COLUMN bound_worker_id text;
ALTER TABLE alien_runtime_task_budgets ADD FOREIGN KEY(organization_id,bound_worker_id) REFERENCES alien_runtime_workers(organization_id,id);
UPDATE alien_runtime_task_budgets b SET bound_worker_id=e.payload->>'target_worker_id'
 FROM alien_entries e WHERE e.task_id=b.task_id AND e.kind='handover' AND e.payload->>'automatic'='true' AND b.fallback_used;
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Use a forward fix; preserve designated continuation workers.'; END $$;
-- +goose StatementEnd
