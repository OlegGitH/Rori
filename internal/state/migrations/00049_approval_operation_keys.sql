-- +goose Up
-- An operation key identifies one proposal within its organization, not
-- across organizations.
ALTER TABLE approvals DROP CONSTRAINT approvals_operation_key_key;
ALTER TABLE approvals ADD CONSTRAINT approvals_organization_operation_key UNIQUE(organization_id,operation_key);
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Approval operation keys are forward only; apply a forward fix.'; END $$;
-- +goose StatementEnd
