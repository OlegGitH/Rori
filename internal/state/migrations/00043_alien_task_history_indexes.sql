-- +goose NO TRANSACTION
-- +goose Up
CREATE INDEX CONCURRENTLY alien_tasks_history_page ON alien_tasks(organization_id,created_at DESC,id DESC);
CREATE INDEX CONCURRENTLY alien_tasks_agent_history_page ON alien_tasks(organization_id,agent_id,created_at DESC,id DESC);

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Forward-only migration; use a forward repair'; END $$;
-- +goose StatementEnd
