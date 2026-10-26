-- +goose Up
ALTER TABLE operations ADD COLUMN trace_context jsonb NOT NULL DEFAULT '{}';
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'forward-only migration'; END $$;
-- +goose StatementEnd
