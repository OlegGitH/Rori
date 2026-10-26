-- +goose Up
-- Credential labels are private tenant metadata. A global uniqueness constraint
-- both leaks another tenant's label existence and prevents legitimate reuse.
DROP INDEX one_active_provider_label;
CREATE UNIQUE INDEX one_active_provider_label
 ON provider_credentials(organization_id,provider,label) WHERE status='active';

-- +goose Down
-- Forward-only: restoring global uniqueness can fail on valid tenant data.
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'organization credential labels require a forward fix'; END $$;
-- +goose StatementEnd
