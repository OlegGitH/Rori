-- +goose Up
CREATE INDEX operations_tenant_created ON operations(tenant_id,created_at DESC);
CREATE INDEX operations_tenant_state ON operations(tenant_id,state);
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'forward-only migration'; END $$;
-- +goose StatementEnd
